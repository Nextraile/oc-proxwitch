package api

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestServerServeGracefulShutdown(t *testing.T) {
	ok := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}
	routes := Routes{
		GetStatus:       ok,
		StreamEvents:    ok,
		ListBurnedIPs:   ok,
		PurgeBurnedIPs:  ok,
		GetBurnedIP:     ok,
		PurgeBurnedIP:   ok,
		ListRotations:   ok,
		CreateRotation:  ok,
		GetRotation:     ok,
		GetMetrics:      ok,
		GetHealth:       ok,
		GetHealthEgress: ok,
		GetHealthReady:  ok,
		GetUsage:        ok,
	}
	server, err := NewServer("127.0.0.1:0", routes, Options{
		AllowedOrigins: []string{"http://localhost:5173"},
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ctx, ln) }()

	client := &http.Client{Timeout: time.Second}
	var resp *http.Response
	deadline := time.Now().Add(time.Second)
	for {
		resp, err = client.Get("http://" + ln.Addr().String() + "/health")
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET /health error = %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health status = %d, want 200", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Serve() after cancel error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve() did not shut down after context cancellation")
	}
}

func TestRouterMountsGatewayAtV1(t *testing.T) {
	noop := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}
	gateway := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(r.URL.Path))
	})
	router, err := NewRouter(Routes{
		GetStatus:       noop,
		StreamEvents:    noop,
		ListBurnedIPs:   noop,
		PurgeBurnedIPs:  noop,
		GetBurnedIP:     noop,
		PurgeBurnedIP:   noop,
		ListRotations:   noop,
		CreateRotation:  noop,
		GetRotation:     noop,
		GetMetrics:      noop,
		GetHealth:       noop,
		GetHealthEgress: noop,
		GetHealthReady:  noop,
		GetUsage:        noop,
		Gateway:         gateway,
	}, Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", http.NoBody))
	if rec.Code != http.StatusAccepted || rec.Body.String() != "/v1/chat/completions" {
		t.Fatalf("gateway route response = %d %q, want 202 /v1/chat/completions", rec.Code, rec.Body.String())
	}
}

func TestRouterWiresEventsRoute(t *testing.T) {
	noop := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}
	streamEvents := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("stream"))
	}
	router, err := NewRouter(Routes{
		GetStatus:       noop,
		StreamEvents:    streamEvents,
		ListBurnedIPs:   noop,
		PurgeBurnedIPs:  noop,
		GetBurnedIP:     noop,
		PurgeBurnedIP:   noop,
		ListRotations:   noop,
		CreateRotation:  noop,
		GetRotation:     noop,
		GetMetrics:      noop,
		GetHealth:       noop,
		GetHealthEgress: noop,
		GetHealthReady:  noop,
		GetUsage:        noop,
	}, Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/events", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "stream" {
		t.Fatalf("events route response = %d %q, want 200 stream", rec.Code, rec.Body.String())
	}
}

func TestRouterMountsHealthOutsideOpenAPI(t *testing.T) {
	noop := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}
	egress := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("egress"))
	}
	ready := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("ready"))
	}
	router, err := NewRouter(Routes{
		GetStatus:       noop,
		StreamEvents:    noop,
		ListBurnedIPs:   noop,
		PurgeBurnedIPs:  noop,
		GetBurnedIP:     noop,
		PurgeBurnedIP:   noop,
		ListRotations:   noop,
		CreateRotation:  noop,
		GetRotation:     noop,
		GetMetrics:      noop,
		GetHealth:       noop,
		GetHealthEgress: egress,
		GetHealthReady:  ready,
		GetUsage:        noop,
	}, Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/egress", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "egress" {
		t.Fatalf("/health/egress response = %d %q, want 200 egress", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if rec.Code != http.StatusServiceUnavailable || rec.Body.String() != "ready" {
		t.Fatalf("/health/ready response = %d %q, want 503 ready", rec.Code, rec.Body.String())
	}
}

func TestRouterMountsUsageOutsideOpenAPI(t *testing.T) {
	noop := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}
	usage := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"window_seconds":300}`))
	}
	router, err := NewRouter(Routes{
		GetStatus:       noop,
		StreamEvents:    noop,
		ListBurnedIPs:   noop,
		PurgeBurnedIPs:  noop,
		GetBurnedIP:     noop,
		PurgeBurnedIP:   noop,
		ListRotations:   noop,
		CreateRotation:  noop,
		GetRotation:     noop,
		GetMetrics:      noop,
		GetHealth:       noop,
		GetHealthEgress: noop,
		GetHealthReady:  noop,
		GetUsage:        usage,
	}, Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/usage", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"window_seconds":300}` {
		t.Fatalf("/usage response = %d %q, want 200 JSON", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("/usage Content-Type = %q, want application/json", got)
	}
}
