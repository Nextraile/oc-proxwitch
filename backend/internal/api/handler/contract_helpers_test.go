package handler_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
	"rotator/backend/internal/storage/sqlite"
)

type testEnvOptions struct {
	egress       rotation.Egress
	activeIP     *domain.IP
	now          time.Time
	egressSource string
	origins      []string
}

type testEnv struct {
	router   http.Handler
	engine   *rotation.Engine
	registry *pool.Registry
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

	db, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open() error = %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(context.Background(), db, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatalf("sqlite.Migrate() error = %v", err)
	}

	now := func() time.Time { return opts.now }
	eventBus := observability.NewEventBus()
	registry, err := pool.NewRegistry(db, pool.Options{
		Now: now,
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
	searcher, err := rotation.NewSearcher(rotation.SearchOptions{
		Egress:      opts.egress,
		Pool:        pool.NewSelector(registry),
		MaxAttempts: 2,
	})
	if err != nil {
		t.Fatalf("rotation.NewSearcher() error = %v", err)
	}
	repo, err := rotation.NewRepo(db)
	if err != nil {
		t.Fatalf("rotation.NewRepo() error = %v", err)
	}
	engine, err := rotation.NewEngine(repo, searcher, rotation.EngineOptions{ActiveIP: opts.activeIP, Events: eventBus})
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
	hub, err := sse.NewHub(eventBus, sse.Options{})
	if err != nil {
		t.Fatalf("sse.NewHub() error = %v", err)
	}
	t.Cleanup(hub.Close)
	sseHandler := sse.NewHandler(hub, sse.HandlerOptions{})

	router, err := api.NewRouter(api.Routes{
		GetStatus:      statusHandler.Get,
		StreamEvents:   sseHandler.ServeHTTP,
		ListBurnedIPs:  burnedHandler.List,
		PurgeBurnedIPs: burnedHandler.DeleteAll,
		GetBurnedIP:    burnedHandler.Get,
		PurgeBurnedIP:  burnedHandler.Delete,
		ListRotations:  rotationHandler.List,
		CreateRotation: rotationHandler.Create,
		GetRotation:    rotationHandler.Get,
		GetMetrics:     metricsHandler.Metrics,
		GetHealth:      metricsHandler.Health,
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

func (f egressFunc) Obtain(ctx context.Context) (string, error) {
	return f(ctx)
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
