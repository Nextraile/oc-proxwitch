package handler_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"

	"rotator/backend/internal/api"
	"rotator/backend/internal/api/handler"
	"rotator/backend/internal/api/jsonapi"
	"rotator/backend/internal/api/openapi"
	"rotator/backend/internal/api/sse"
	"rotator/backend/internal/domain"
	"rotator/backend/internal/observability"
	"rotator/backend/internal/observability/metrics"
	"rotator/backend/internal/pool"
	"rotator/backend/internal/rotation"
)

type fakeBurnStore struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[domain.IP]domain.BurnedIP
}

func newFakeBurnStore(now func() time.Time) *fakeBurnStore {
	return &fakeBurnStore{now: now, entries: make(map[domain.IP]domain.BurnedIP)}
}

func (s *fakeBurnStore) Burn(_ context.Context, ip domain.IP, reason domain.BurnReason) error {
	if !reason.Valid() {
		return domain.ErrInvalidBurnReason
	}
	now := s.now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[ip] = domain.BurnedIP{
		IP:        ip,
		Reason:    reason,
		BurnedAt:  now,
		ExpiresAt: now.Add(reason.TTL()),
	}
	return nil
}

func (s *fakeBurnStore) IsBurned(_ context.Context, ip domain.IP) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[ip]
	return ok && entry.ExpiresAt.After(s.now().UTC()), nil
}

func (s *fakeBurnStore) List(_ context.Context, filter pool.Filter) ([]domain.BurnedIP, error) {
	if filter.Reason != nil && !filter.Reason.Valid() {
		return nil, domain.ErrInvalidBurnReason
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	entries := make([]domain.BurnedIP, 0, len(s.entries))
	for _, entry := range s.entries {
		if !entry.ExpiresAt.After(now) {
			continue
		}
		if filter.Reason != nil && entry.Reason != *filter.Reason {
			continue
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if !entries[i].BurnedAt.Equal(entries[j].BurnedAt) {
			return entries[i].BurnedAt.After(entries[j].BurnedAt)
		}
		return entries[i].IP < entries[j].IP
	})
	return entries, nil
}

func (s *fakeBurnStore) Purge(_ context.Context, ip domain.IP) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[ip]; !ok {
		return domain.ErrBurnedIPNotFound
	}
	delete(s.entries, ip)
	return nil
}

func (s *fakeBurnStore) PurgeByReason(_ context.Context, reason domain.BurnReason) (int64, error) {
	if !reason.Valid() {
		return 0, domain.ErrInvalidBurnReason
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int64
	for ip, entry := range s.entries {
		if entry.Reason == reason {
			delete(s.entries, ip)
			count++
		}
	}
	return count, nil
}

func (s *fakeBurnStore) PurgeAll(_ context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := int64(len(s.entries))
	s.entries = make(map[domain.IP]domain.BurnedIP)
	return count, nil
}

type fakePool struct {
	store *fakeBurnStore
}

func (p fakePool) IsEligible(candidate, activeIP domain.IP) bool {
	if candidate == activeIP {
		return false
	}
	burned, err := p.store.IsBurned(context.Background(), candidate)
	return err == nil && !burned
}

type fakeRotationStore struct {
	mu        sync.Mutex
	rotations map[string]domain.Rotation
}

func newFakeRotationStore() *fakeRotationStore {
	return &fakeRotationStore{rotations: make(map[string]domain.Rotation)}
}

func cloneTestRotation(rot domain.Rotation) domain.Rotation {
	if rot.ActiveIPBefore != nil {
		value := *rot.ActiveIPBefore
		rot.ActiveIPBefore = &value
	}
	if rot.ActiveIPAfter != nil {
		value := *rot.ActiveIPAfter
		rot.ActiveIPAfter = &value
	}
	if rot.CompletedAt != nil {
		value := *rot.CompletedAt
		rot.CompletedAt = &value
	}
	if rot.Error != nil {
		value := *rot.Error
		rot.Error = &value
	}
	return rot
}

func (s *fakeRotationStore) Insert(_ context.Context, rot domain.Rotation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rotations[rot.ID] = cloneTestRotation(rot)
	return nil
}

func (s *fakeRotationStore) Update(_ context.Context, rot domain.Rotation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rotations[rot.ID]; !ok {
		return domain.ErrRotationNotFound
	}
	s.rotations[rot.ID] = cloneTestRotation(rot)
	return nil
}

func (s *fakeRotationStore) Get(_ context.Context, id string) (domain.Rotation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rot, ok := s.rotations[id]
	if !ok {
		return domain.Rotation{}, domain.ErrRotationNotFound
	}
	return cloneTestRotation(rot), nil
}

func (s *fakeRotationStore) List(_ context.Context, filter rotation.ListFilter) ([]domain.Rotation, error) {
	if filter.Status != nil && !filter.Status.Valid() {
		return nil, domain.ErrInvalidRotationStatus
	}
	if filter.Trigger != nil && !filter.Trigger.Valid() {
		return nil, domain.ErrInvalidTrigger
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rotations := make([]domain.Rotation, 0, len(s.rotations))
	for _, rot := range s.rotations {
		if filter.Status != nil && rot.Status != *filter.Status {
			continue
		}
		if filter.Trigger != nil && rot.Trigger != *filter.Trigger {
			continue
		}
		rotations = append(rotations, cloneTestRotation(rot))
	}
	sort.Slice(rotations, func(i, j int) bool {
		if !rotations[i].StartedAt.Equal(rotations[j].StartedAt) {
			return rotations[i].StartedAt.After(rotations[j].StartedAt)
		}
		return rotations[i].ID > rotations[j].ID
	})
	return rotations, nil
}

type testEnvOptions struct {
	egress          rotation.Egress
	activeIP        *domain.IP
	now             time.Time
	egressSource    string
	origins         []string
	rotationWaitMax time.Duration
	providerHealthy func(context.Context) bool
	egressMode      string
	warpVerifyTrace bool
}

type testEnv struct {
	router   http.Handler
	engine   *rotation.Engine
	registry *fakeBurnStore
	metrics  *metrics.Metrics
	now      time.Time
}

func newTestEnv(t *testing.T, opts testEnvOptions) *testEnv {
	t.Helper()
	if opts.now.IsZero() {
		opts.now = time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	}
	if opts.egress == nil {
		opts.egress = egressFunc(func(context.Context) (string, error) {
			return "203.0.113.50", nil
		})
	}
	if opts.egressSource == "" {
		opts.egressSource = "manual"
	}
	if opts.origins == nil {
		opts.origins = []string{"http://localhost:5173"}
	}

	now := func() time.Time { return opts.now }
	eventBus := observability.NewEventBus()
	registry := newFakeBurnStore(now)
	searcher, err := rotation.NewSearcher(rotation.SearchOptions{
		Egress:      opts.egress,
		Pool:        fakePool{store: registry},
		MaxAttempts: 2,
	})
	if err != nil {
		t.Fatalf("rotation.NewSearcher() error = %v", err)
	}
	repo := newFakeRotationStore()
	engine, err := rotation.NewEngine(repo, searcher, rotation.EngineOptions{
		ActiveIP:        opts.activeIP,
		Events:          eventBus,
		RotationWaitMax: opts.rotationWaitMax,
	})
	if err != nil {
		t.Fatalf("rotation.NewEngine() error = %v", err)
	}

	statusBuilder := observability.NewStatusBuilder(observability.StatusBuilderOptions{
		EgressSource: opts.egressSource,
		StartedAt:    opts.now.Add(-5 * time.Second),
		Now:          now,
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
	burnedHandler := handler.NewBurnedHandler(registry, collector, handler.BurnedHandlerOptions{Now: now})
	rotationHandler := handler.NewRotationHandler(engine, repo, registry, collector)
	metricsHandler := handler.NewMetricsHandler(collector)
	if opts.providerHealthy == nil {
		opts.providerHealthy = func(context.Context) bool { return true }
	}
	if opts.egressMode == "" {
		opts.egressMode = "proxy"
	}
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
		ProviderHealthy: opts.providerHealthy,
		EgressSource:    opts.egressSource,
		EgressMode:      opts.egressMode,
		WarpVerifyTrace: opts.warpVerifyTrace,
		Now:             now,
	})
	usageHandler := handler.NewUsageHandler(handler.UsageOptions{Now: now})
	hub, err := sse.NewHub(eventBus, sse.Options{})
	if err != nil {
		t.Fatalf("sse.NewHub() error = %v", err)
	}
	t.Cleanup(hub.Close)
	sseHandler := sse.NewHandler(hub, sse.HandlerOptions{})

	router, err := api.NewRouter(api.Routes{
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
		AllowedOrigins: opts.origins,
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("api.NewRouter() error = %v", err)
	}

	return &testEnv{
		router:   router,
		engine:   engine,
		registry: registry,
		metrics:  collector,
		now:      opts.now,
	}
}

func (e *testEnv) request(t *testing.T, method, target, body string, headers map[string]string) (*httptest.ResponseRecorder, *http.Request) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", jsonapi.MediaType)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec, req
}

func (e *testEnv) do(t *testing.T, method, target, body string) (*httptest.ResponseRecorder, *http.Request) {
	t.Helper()
	return e.request(t, method, target, body, nil)
}

type egressFunc func(context.Context) (string, error)

func (f egressFunc) Acquire(ctx context.Context) (rotation.Lease, error) {
	ip, err := f(ctx)
	if err != nil {
		return rotation.Lease{}, err
	}
	var once sync.Once
	return rotation.Lease{
		IP:          ip,
		DialContext: func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("not used") },
		Close: func() error {
			once.Do(func() {})
			return nil
		},
	}, nil
}

var (
	contractRouterOnce sync.Once
	contractRouter     routers.Router
	contractRouterErr  error
)

func findContractRoute(req *http.Request) (*routers.Route, map[string]string, error) {
	contractRouterOnce.Do(func() {
		spec, err := openapi.GetSpec()
		if err != nil {
			contractRouterErr = err
			return
		}
		spec.Servers = nil
		contractRouter, contractRouterErr = gorillamux.NewRouter(spec)
	})
	if contractRouterErr != nil {
		return nil, nil, contractRouterErr
	}
	return contractRouter.FindRoute(req)
}

func assertResponseContract(t *testing.T, req *http.Request, rec *httptest.ResponseRecorder) {
	t.Helper()
	route, pathParams, err := findContractRoute(req)
	if err != nil {
		t.Fatalf("find OpenAPI route for %s %s: %v", req.Method, req.URL.String(), err)
	}
	options := &openapi3filter.Options{IncludeResponseStatus: true}
	input := &openapi3filter.RequestValidationInput{
		Request:    req,
		PathParams: pathParams,
		Route:      route,
		Options:    options,
	}
	responseInput := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: input,
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Body:                   io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
		Options:                options,
	}
	if err := openapi3filter.ValidateResponse(req.Context(), responseInput); err != nil {
		t.Fatalf("%s %s response does not match OpenAPI: %v\nbody=%s",
			req.Method, req.URL.String(), err, rec.Body.String())
	}
}
