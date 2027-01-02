package integration

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rotator/backend/internal/api"
	"rotator/backend/internal/api/handler"
	"rotator/backend/internal/api/jsonapi"
	"rotator/backend/internal/api/sse"
	"rotator/backend/internal/domain"
	"rotator/backend/internal/egress"
	"rotator/backend/internal/observability"
	"rotator/backend/internal/observability/metrics"
	"rotator/backend/internal/pool"
	"rotator/backend/internal/rotation"
	"rotator/backend/internal/storage/sqlite"
)

type scriptedEgress struct {
	mu    sync.Mutex
	ips   []string
	calls int
}

func (e *scriptedEgress) Acquire(ctx context.Context) (egress.Lease, error) {
	if err := ctx.Err(); err != nil {
		return egress.Lease{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.calls >= len(e.ips) {
		return egress.Lease{}, fmt.Errorf("scripted egress exhausted after %d calls", e.calls)
	}
	ip := e.ips[e.calls]
	e.calls++
	return egress.Lease{
		IP:          ip,
		DialContext: func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("not used") },
		Close:       func() error { return nil },
	}, nil
}

type appOptions struct {
	egress        rotation.Egress
	ttls          map[domain.BurnReason]time.Duration
	purgeInterval time.Duration
	minInterval   time.Duration
	maxAttempts   int
}

type testApp struct {
	baseURL  string
	db       *sql.DB
	registry *pool.Registry
	engine   *rotation.Engine
	eventBus *observability.InProcessEventBus
	hub      *sse.Hub

	cancel      context.CancelFunc
	stopWatch   chan struct{}
	errCh       chan error
	shutdownMu  sync.Once
	shutdownErr error
}

func startApp(t *testing.T, opts appOptions) *testApp {
	t.Helper()
	if opts.egress == nil {
		t.Fatalf("startApp: egress is required")
	}
	ctx, cancel := context.WithCancel(context.Background())

	db, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open() error = %v", err)
	}
	db.SetMaxOpenConns(1)
	if err := sqlite.Migrate(ctx, db, filepath.Join("..", "migrations")); err != nil {
		t.Fatalf("sqlite.Migrate() error = %v", err)
	}

	eventBus := observability.NewEventBus()
	registry, err := pool.NewRegistry(db, pool.Options{
		TTLs:          opts.ttls,
		PurgeInterval: opts.purgeInterval,
		OnBurned: func(entry domain.BurnedIP) {
			eventBus.Publish(observability.NewIPBurnedEvent(entry))
		},
		OnPurged: func(ip *domain.IP, reason *domain.BurnReason, source string) {
			eventBus.Publish(observability.NewIPPurgedEvent(ip, reason, source))
		},
	})
	if err != nil {
		t.Fatalf("pool.NewRegistry() error = %v", err)
	}
	registry.Start(ctx)

	searcher, err := rotation.NewSearcher(rotation.SearchOptions{
		Egress:      opts.egress,
		Pool:        pool.NewSelector(registry),
		MaxAttempts: opts.maxAttempts,
		MinInterval: opts.minInterval,
	})
	if err != nil {
		t.Fatalf("rotation.NewSearcher() error = %v", err)
	}
	rotationRepo, err := rotation.NewRepo(db)
	if err != nil {
		t.Fatalf("rotation.NewRepo() error = %v", err)
	}
	engine, err := rotation.NewEngine(rotationRepo, searcher, rotation.EngineOptions{Events: eventBus})
	if err != nil {
		t.Fatalf("rotation.NewEngine() error = %v", err)
	}

	statusBuilder := observability.NewStatusBuilder(observability.StatusBuilderOptions{
		EgressSource: "manual",
		StartedAt:    time.Now(),
		State: func() observability.StatusState {
			rotationID := engine.CurrentRotationID()
			state := observability.StatusState{Searching: rotationID != ""}
			if rotationID != "" {
				state.CurrentRotationID = &rotationID
			}
			if activeIP := engine.ActiveIP(); activeIP != nil {
				value := string(*activeIP)
				state.ActiveIP = &value
			}
			return state
		},
	})

	collector := metrics.New()
	statusHandler := handler.NewStatusHandler(statusBuilder)
	burnedHandler := handler.NewBurnedHandler(registry, collector, handler.BurnedHandlerOptions{Now: time.Now})
	rotationHandler := handler.NewRotationHandler(engine, rotationRepo, registry, collector)
	metricsHandler := handler.NewMetricsHandler(collector)
	healthHandler := handler.NewHealthHandler(handler.HealthOptions{
		Lease: func() handler.LeaseSnapshot {
			snapshot := engine.LeaseStatus()
			return handler.LeaseSnapshot{
				IP:            snapshot.IP,
				Source:        snapshot.Source,
				AcquiredAt:    snapshot.AcquiredAt,
				HasLease:      snapshot.HasLease,
				HasDialer:     snapshot.HasDialer,
				TraceChecked:  snapshot.TraceChecked,
				TraceVerified: snapshot.TraceVerified,
			}
		},
		ProviderHealthy: func(context.Context) bool { return true },
		EgressSource:    "manual",
		EgressMode:      "proxy",
	})
	usageHandler := handler.NewUsageHandler(handler.UsageOptions{Now: time.Now})
	hub, err := sse.NewHub(eventBus, sse.Options{})
	if err != nil {
		t.Fatalf("sse.NewHub() error = %v", err)
	}
	sseHandler := sse.NewHandler(hub, sse.HandlerOptions{})

	server, err := api.NewServer("127.0.0.1:0", api.Routes{
		GetStatus:       statusHandler.Get,
		StreamEvents:    sseHandler.ServeHTTP,
		ListBurnedIPs:   burnedHandler.List,
		PurgeBurnedIPs:  burnedHandler.DeleteAll,
		GetBurnedIP:     burnedHandler.Get,
		PurgeBurnedIP:   burnedHandler.Delete,
		ListRotations:   rotationHandler.List,
		CreateRotation:  rotationHandler.Create,
		GetRotation:     rotationHandler.Get,
		GetMetrics:      metricsHandler.Metrics,
		GetHealth:       metricsHandler.Health,
		GetHealthEgress: healthHandler.GetEgress,
		GetHealthReady:  healthHandler.GetReady,
		GetUsage:        usageHandler.Get,
	}, api.Options{
		AllowedOrigins: []string{"http://localhost:5173"},
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("api.NewServer() error = %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ctx, ln) }()

	stopWatch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			hub.Close()
		case <-stopWatch:
		}
	}()

	app := &testApp{
		baseURL:   "http://" + ln.Addr().String(),
		db:        db,
		registry:  registry,
		engine:    engine,
		eventBus:  eventBus,
		hub:       hub,
		cancel:    cancel,
		stopWatch: stopWatch,
		errCh:     errCh,
	}
	t.Cleanup(func() {
		if err := app.shutdown(); err != nil {
			t.Errorf("app shutdown error = %v", err)
		}
	})
	waitForHealth(t, app.baseURL)
	return app
}

func (a *testApp) shutdown() error {
	a.shutdownMu.Do(func() {
		a.cancel()
		select {
		case err := <-a.errCh:
			if err != nil {
				a.shutdownErr = err
			}
		case <-time.After(2 * time.Second):
			a.shutdownErr = errors.New("server did not shut down within timeout")
		}
		close(a.stopWatch)
		a.hub.Close()
		a.registry.Stop()
		if err := a.db.Close(); err != nil {
			a.shutdownErr = errors.Join(a.shutdownErr, err)
		}
	})
	return a.shutdownErr
}

func waitForHealth(t *testing.T, baseURL string) {
	t.Helper()
	client := &http.Client{Timeout: 200 * time.Millisecond}
	deadline := time.Now().Add(time.Second)
	for {
		resp, err := client.Get(baseURL + "/health")
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && string(body) == "ok" {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET /health failed: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (a *testApp) request(t *testing.T, method, path, body string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, a.baseURL+path, reader)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", jsonapi.MediaType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s error = %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s response error = %v", method, path, err)
	}
	return resp, data
}

func postRotation(t *testing.T, app *testApp, burnCurrent bool, note string) string {
	t.Helper()
	payload := map[string]any{
		"data": map[string]any{
			"type": "rotations",
			"attributes": map[string]any{
				"trigger":      "manual",
				"burn-current": burnCurrent,
				"note":         note,
			},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal rotation request: %v", err)
	}
	resp, data := app.request(t, http.MethodPost, "/api/v1/rotations", string(body))
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST rotation status = %d, want 202: %s", resp.StatusCode, data)
	}
	var doc struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode rotation response: %v", err)
	}
	if doc.Data.ID == "" {
		t.Fatalf("rotation response missing id: %s", data)
	}
	if got := resp.Header.Get("Location"); got != "/api/v1/rotations/"+doc.Data.ID {
		t.Fatalf("Location = %q, want /api/v1/rotations/%s", got, doc.Data.ID)
	}
	return doc.Data.ID
}

type statusAttributes struct {
	ActiveIP          *string `json:"active-ip"`
	EgressSource      string  `json:"egress-source"`
	Searching         bool    `json:"searching"`
	CurrentRotationID *string `json:"current-rotation-id"`
}

func getStatus(t *testing.T, app *testApp) statusAttributes {
	t.Helper()
	resp, data := app.request(t, http.MethodGet, "/api/v1/status", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET status = %d, want 200: %s", resp.StatusCode, data)
	}
	var doc struct {
		Data struct {
			Attributes statusAttributes `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	return doc.Data.Attributes
}

func waitForStatusActiveIP(t *testing.T, app *testApp, want string) statusAttributes {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		status := getStatus(t, app)
		if status.ActiveIP != nil && *status.ActiveIP == want &&
			!status.Searching && status.CurrentRotationID == nil {
			return status
		}
		if time.Now().After(deadline) {
			t.Fatalf("status did not reach active-ip %q; last = %+v", want, status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type burnListDocument struct {
	Data []struct {
		ID         string         `json:"id"`
		Attributes map[string]any `json:"attributes"`
	} `json:"data"`
	Meta struct {
		Total int `json:"total"`
	} `json:"meta"`
}

func getBurnList(t *testing.T, app *testApp) burnListDocument {
	t.Helper()
	resp, data := app.request(t, http.MethodGet, "/api/v1/burned-ips", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET burned-ips = %d, want 200: %s", resp.StatusCode, data)
	}
	var doc burnListDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode burned list: %v", err)
	}
	return doc
}

type sseFrame struct {
	Event string
	Data  []byte
}

type sseStream struct {
	resp      *http.Response
	cancel    context.CancelFunc
	frames    chan sseFrame
	done      chan struct{}
	closeOnce sync.Once
}

func openSSE(t *testing.T, app *testApp) *sseStream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, app.baseURL+"/api/v1/events", nil)
	if err != nil {
		cancel()
		t.Fatalf("NewRequest() error = %v", err)
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatalf("GET events error = %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		cancel()
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		t.Fatalf("GET events status = %d, want 200: %s", resp.StatusCode, data)
	}
	if got := resp.Header.Get("Content-Type"); got != "text/event-stream" {
		cancel()
		_ = resp.Body.Close()
		t.Fatalf("events Content-Type = %q, want text/event-stream", got)
	}

	frames := make(chan sseFrame, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(frames)
		scanner := bufio.NewScanner(resp.Body)
		var (
			name string
			data strings.Builder
		)
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case strings.HasPrefix(line, "event: "):
				name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				data.WriteString(strings.TrimPrefix(line, "data: "))
			case line == "" && name != "":
				frame := sseFrame{Event: name, Data: []byte(data.String())}
				select {
				case frames <- frame:
				case <-ctx.Done():
					return
				}
				name = ""
				data.Reset()
			}
		}
	}()

	stream := &sseStream{resp: resp, cancel: cancel, frames: frames, done: done}
	t.Cleanup(stream.Close)
	return stream
}

func (s *sseStream) Close() {
	s.closeOnce.Do(func() {
		s.cancel()
		_ = s.resp.Body.Close()
		<-s.done
	})
}

func waitForEvents(t *testing.T, stream *sseStream, timeout time.Duration, names ...string) map[string]map[string]any {
	t.Helper()
	remaining := make(map[string]struct{}, len(names))
	for _, name := range names {
		remaining[name] = struct{}{}
	}
	got := make(map[string]map[string]any, len(names))
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for len(remaining) > 0 {
		select {
		case frame, ok := <-stream.frames:
			if !ok {
				t.Fatalf("SSE stream closed while waiting for events %v; got %v", names, eventNames(got))
			}
			if _, wanted := remaining[frame.Event]; !wanted {
				continue
			}
			var payload map[string]any
			if err := json.Unmarshal(frame.Data, &payload); err != nil {
				t.Fatalf("event %q data is not plain JSON object: %v (%q)", frame.Event, err, frame.Data)
			}
			got[frame.Event] = payload
			delete(remaining, frame.Event)
		case <-timer.C:
			t.Fatalf("timed out waiting for SSE events %v; got %v", names, eventNames(got))
		}
	}
	return got
}

func eventNames(events map[string]map[string]any) []string {
	names := make([]string, 0, len(events))
	for name := range events {
		names = append(names, name)
	}
	return names
}

func requireString(t *testing.T, payload map[string]any, key, want string) {
	t.Helper()
	if got, _ := payload[key].(string); got != want {
		t.Fatalf("%s = %#v, want %q (payload=%v)", key, payload[key], want, payload)
	}
}

func requireTimestamp(t *testing.T, payload map[string]any, key string) time.Time {
	t.Helper()
	raw, ok := payload[key].(string)
	if !ok || raw == "" {
		t.Fatalf("%s = %#v, want RFC3339 timestamp", key, payload[key])
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t.Fatalf("%s = %q is not RFC3339: %v", key, raw, err)
	}
	return parsed
}

func assertRotationStarted(t *testing.T, payload map[string]any, id string) {
	t.Helper()
	requireString(t, payload, "id", id)
	requireString(t, payload, "trigger", "manual")
	requireTimestamp(t, payload, "started-at")
}

func assertRotationAttempt(t *testing.T, payload map[string]any, id string, attempt int, outcome, candidate string) {
	t.Helper()
	requireString(t, payload, "id", id)
	if got, _ := payload["attempt"].(float64); int(got) != attempt {
		t.Fatalf("attempt = %#v, want %d", payload["attempt"], attempt)
	}
	requireString(t, payload, "outcome", outcome)
	requireString(t, payload, "candidate", candidate)
}

func assertRotationSucceeded(t *testing.T, payload map[string]any, id, newIP string, attempts int) {
	t.Helper()
	requireString(t, payload, "id", id)
	requireString(t, payload, "new-ip", newIP)
	if got, _ := payload["attempts"].(float64); int(got) != attempts {
		t.Fatalf("attempts = %#v, want %d", payload["attempts"], attempts)
	}
}

func assertIPActivated(t *testing.T, payload map[string]any, ip string) {
	t.Helper()
	requireString(t, payload, "ip", ip)
}

func TestStartupActiveIPNullThenFirstRotation_R18(t *testing.T) {
	app := startApp(t, appOptions{
		egress: &scriptedEgress{ips: []string{"203.0.113.10"}},
	})
	status := getStatus(t, app)
	if status.ActiveIP != nil {
		t.Fatalf("startup active-ip = %v, want null (R18)", *status.ActiveIP)
	}
	if status.Searching || status.CurrentRotationID != nil {
		t.Fatalf("startup searching/current-rotation-id = %v/%v, want false/nil",
			status.Searching, status.CurrentRotationID)
	}

	id := postRotation(t, app, false, "first rotation")
	status = waitForStatusActiveIP(t, app, "203.0.113.10")
	if status.EgressSource != "manual" {
		t.Fatalf("egress-source = %q, want manual", status.EgressSource)
	}

	resp, data := app.request(t, http.MethodGet, "/api/v1/rotations/"+id, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET rotation = %d, want 200: %s", resp.StatusCode, data)
	}
	var doc struct {
		Data struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode rotation: %v", err)
	}
	if doc.Data.Attributes["status"] != "succeeded" ||
		doc.Data.Attributes["active-ip-before"] != nil ||
		doc.Data.Attributes["active-ip-after"] != "203.0.113.10" {
		t.Fatalf("rotation attributes = %v", doc.Data.Attributes)
	}
}

func TestRotationFlowEventsStatusAndBurnList(t *testing.T) {
	app := startApp(t, appOptions{
		egress: &scriptedEgress{ips: []string{"203.0.113.10", "203.0.113.20"}},
	})
	stream := openSSE(t, app)

	id1 := postRotation(t, app, false, "initial activation")
	events := waitForEvents(t, stream, 3*time.Second,
		"rotation.started", "rotation.attempt", "rotation.succeeded", "ip.activated")
	assertRotationStarted(t, events["rotation.started"], id1)
	assertRotationAttempt(t, events["rotation.attempt"], id1, 1, "valid", "203.0.113.10")
	assertRotationSucceeded(t, events["rotation.succeeded"], id1, "203.0.113.10", 1)
	assertIPActivated(t, events["ip.activated"], "203.0.113.10")
	waitForStatusActiveIP(t, app, "203.0.113.10")

	id2 := postRotation(t, app, true, "burn old ip")
	events = waitForEvents(t, stream, 3*time.Second,
		"rotation.started", "rotation.attempt", "rotation.succeeded", "ip.activated", "ip.burned")
	assertRotationStarted(t, events["rotation.started"], id2)
	assertRotationAttempt(t, events["rotation.attempt"], id2, 1, "valid", "203.0.113.20")
	assertRotationSucceeded(t, events["rotation.succeeded"], id2, "203.0.113.20", 1)
	assertIPActivated(t, events["ip.activated"], "203.0.113.20")
	requireString(t, events["ip.burned"], "ip", "203.0.113.10")
	requireString(t, events["ip.burned"], "reason", "manual")
	requireTimestamp(t, events["ip.burned"], "expires-at")

	waitForStatusActiveIP(t, app, "203.0.113.20")
	burned := getBurnList(t, app)
	if burned.Meta.Total != 1 || len(burned.Data) != 1 {
		t.Fatalf("burn list total/data = %d/%d, want 1/1", burned.Meta.Total, len(burned.Data))
	}
	if burned.Data[0].ID != "203.0.113.10" || burned.Data[0].Attributes["reason"] != "manual" {
		t.Fatalf("burn list entry = %+v, want old IP manual", burned.Data[0])
	}
}

func TestManualPurge(t *testing.T) {
	app := startApp(t, appOptions{
		egress: &scriptedEgress{ips: []string{"203.0.113.10", "203.0.113.20"}},
	})
	postRotation(t, app, false, "initial activation")
	waitForStatusActiveIP(t, app, "203.0.113.10")
	postRotation(t, app, true, "burn old ip")
	waitForStatusActiveIP(t, app, "203.0.113.20")

	burned := getBurnList(t, app)
	if burned.Meta.Total != 1 || burned.Data[0].ID != "203.0.113.10" {
		t.Fatalf("burn list before purge = %+v", burned)
	}

	stream := openSSE(t, app)
	resp, data := app.request(t, http.MethodDelete, "/api/v1/burned-ips/"+url.PathEscape("203.0.113.10"), "")
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE burned ip = %d, want 204: %s", resp.StatusCode, data)
	}
	events := waitForEvents(t, stream, 2*time.Second, "ip.purged")
	requireString(t, events["ip.purged"], "source", "manual")
	requireString(t, events["ip.purged"], "ip", "203.0.113.10")

	burned = getBurnList(t, app)
	if burned.Meta.Total != 0 || len(burned.Data) != 0 {
		t.Fatalf("burn list after purge = %+v, want empty", burned)
	}
}

func TestTTLPurge(t *testing.T) {
	app := startApp(t, appOptions{
		egress: &scriptedEgress{ips: []string{"203.0.113.30", "203.0.113.40"}},
		ttls: map[domain.BurnReason]time.Duration{
			domain.BurnReasonManual: 200 * time.Millisecond,
		},
		purgeInterval: 20 * time.Millisecond,
	})
	postRotation(t, app, false, "initial activation")
	waitForStatusActiveIP(t, app, "203.0.113.30")

	stream := openSSE(t, app)
	postRotation(t, app, true, "short ttl burn")
	events := waitForEvents(t, stream, 3*time.Second, "ip.purged")
	requireString(t, events["ip.purged"], "source", "ttl")
	waitForStatusActiveIP(t, app, "203.0.113.40")

	burned := getBurnList(t, app)
	if burned.Meta.Total != 0 || len(burned.Data) != 0 {
		t.Fatalf("burn list after TTL purge = %+v, want empty", burned)
	}
}

func TestGracefulShutdownClosesActiveSSE(t *testing.T) {
	app := startApp(t, appOptions{
		egress: &scriptedEgress{ips: []string{"203.0.113.10"}},
	})
	stream := openSSE(t, app)
	if err := app.shutdown(); err != nil {
		t.Fatalf("shutdown() error = %v", err)
	}
	select {
	case _, ok := <-stream.frames:
		if ok {
			t.Fatal("unexpected SSE frame during shutdown")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SSE stream did not close on shutdown")
	}
}
