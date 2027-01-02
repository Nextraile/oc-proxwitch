package gateway

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/observability/metrics"
	"rotator/backend/internal/rotation"
)

const (
	defaultMaxRetries        = 7
	defaultProbeThreshold    = 102400
	defaultProbeMaxTokens    = 1
	defaultMaxRetryBodyBytes = 10485760
	defaultUpstreamTimeout   = 120 * time.Second
	defaultStreamTimeout     = 600 * time.Second
)

// Engine is the rotation engine surface used by the gateway.
type Engine interface {
	WaitForLease(ctx context.Context, timeout time.Duration) (rotation.Lease, error)
	BurnAndRotateAsync(ctx context.Context, ip string, reason domain.BurnReason) error
	StreamStarted()
	StreamFinished()
}

// Options configures the gateway data plane.
type Options struct {
	Upstream UpstreamOptions

	EgressMode   string
	EgressSource string

	ModelDiscoveryEnabled bool
	ModelCatalog          ModelCatalogStore
	ModelDiscoveryFailed  func() bool
	UsageStore            UsageStore

	MaxRetries          int
	ProbeThresholdBytes int64
	ProbeMaxTokens      int
	DisableProbe        bool
	MaxRetryBodyBytes   int64
	UpstreamTimeout     time.Duration
	StreamTimeout       time.Duration
	RotationWaitMax     time.Duration
	TimeoutRetryMax     int
	TimeoutBackoffBase  time.Duration
	TimeoutBackoffMax   time.Duration

	Metrics *metrics.Metrics
	Logger  *slog.Logger
}

// Gateway handles /v1/* client requests through the rotation engine leases.
type Gateway struct {
	engine    Engine
	forwarder *Forwarder
	opts      Options
	metrics   *metrics.Metrics
	logger    *slog.Logger
	inFlight  atomic.Int64
}

// New creates a gateway. Call Register or Handler to mount it.
func New(engine Engine, opts Options) (*Gateway, error) {
	if engine == nil {
		return nil, errors.New("gateway: rotation engine is required")
	}
	if opts.EgressMode == "" {
		opts.EgressMode = "proxy"
	}
	if opts.ModelDiscoveryEnabled && opts.ModelCatalog == nil {
		return nil, errors.New("gateway: model catalog store is required when model discovery is enabled")
	}
	if opts.MaxRetries <= 0 {
		opts.MaxRetries = defaultMaxRetries
	}
	if opts.ProbeThresholdBytes <= 0 {
		opts.ProbeThresholdBytes = defaultProbeThreshold
	}
	if opts.ProbeMaxTokens <= 0 {
		opts.ProbeMaxTokens = defaultProbeMaxTokens
	}
	if opts.MaxRetryBodyBytes <= 0 {
		opts.MaxRetryBodyBytes = defaultMaxRetryBodyBytes
	}
	if opts.UpstreamTimeout <= 0 {
		opts.UpstreamTimeout = defaultUpstreamTimeout
	}
	if opts.StreamTimeout <= 0 {
		opts.StreamTimeout = defaultStreamTimeout
	}
	if opts.RotationWaitMax <= 0 {
		opts.RotationWaitMax = rotation.DefaultRotationWaitMax
	}
	if opts.TimeoutRetryMax <= 0 {
		opts.TimeoutRetryMax = rotation.DefaultTimeoutRetryMax
	}
	if opts.TimeoutBackoffBase <= 0 {
		opts.TimeoutBackoffBase = rotation.DefaultTimeoutBackoffBase
	}
	if opts.TimeoutBackoffMax <= 0 {
		opts.TimeoutBackoffMax = rotation.DefaultTimeoutBackoffMax
	}
	if opts.Metrics == nil {
		opts.Metrics = metrics.New()
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	upstream, err := NewUpstream(opts.Upstream)
	if err != nil {
		return nil, err
	}
	return &Gateway{
		engine:    engine,
		forwarder: NewForwarder(upstream),
		opts:      opts,
		metrics:   opts.Metrics,
		logger:    opts.Logger,
	}, nil
}

// Register mounts the gateway on a mux under /v1/.
func (g *Gateway) Register(mux *http.ServeMux) {
	if mux == nil {
		return
	}
	mux.Handle("/v1/", g)
}

// Handler returns the gateway as an http.Handler.
func (g *Gateway) Handler() http.Handler {
	return g
}

// InFlight returns the number of gateway requests currently being served.
func (g *Gateway) InFlight() int32 {
	return int32(g.inFlight.Load())
}

// ServeHTTP implements the /v1/* wildcard data plane.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.inFlight.Add(1)
	defer g.inFlight.Add(-1)
	start := time.Now()
	tracker := &statusRecorder{ResponseWriter: w}
	defer func() {
		status := tracker.status
		if status == 0 {
			status = http.StatusOK
		}
		g.metrics.RecordGatewayRequest(r.URL.Path, r.Method, status, time.Since(start))
	}()

	if !strings.HasPrefix(r.URL.Path, "/v1/") {
		http.NotFound(tracker, r)
		return
	}
	if g.serveCachedModels(tracker, r) {
		return
	}
	if r.Body != nil {
		defer func() { _ = r.Body.Close() }()
	}
	body, err := readRequestBody(r, g.opts.MaxRetryBodyBytes)
	if err != nil {
		writePlain(tracker, http.StatusBadRequest, "invalid request body")
		return
	}
	plan, err := g.forwarder.upstream.Plan(r)
	if err != nil {
		writePlain(tracker, http.StatusBadGateway, "invalid upstream target")
		return
	}
	model, streamRequested := body.inspectJSON()
	if strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream") {
		streamRequested = true
	}
	plan.Model = model
	g.handle(r.Context(), tracker, plan, body, model, streamRequested, start)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status != 0 {
		return
	}
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(data)
}

func (r *statusRecorder) Flush() {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
