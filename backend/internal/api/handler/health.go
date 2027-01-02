package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

const providerHealthTimeout = 2 * time.Second

// LeaseSnapshot is the local health view of the active egress lease.
// It intentionally avoids importing egress or storage.
type LeaseSnapshot struct {
	IP            string
	Source        string
	AcquiredAt    time.Time
	HasLease      bool
	HasDialer     bool
	TraceChecked  bool
	TraceVerified bool
}

// HealthOptions configures HealthHandler.
type HealthOptions struct {
	Lease           func() LeaseSnapshot
	ProviderHealthy func(ctx context.Context) bool
	EgressSource    string
	EgressMode      string
	WarpVerifyTrace bool
	Now             func() time.Time
}

// HealthHandler serves /health/egress and /health/ready.
type HealthHandler struct {
	opts HealthOptions
}

// NewHealthHandler creates health handler.
func NewHealthHandler(opts HealthOptions) *HealthHandler {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &HealthHandler{opts: opts}
}

type egressHealthResponse struct {
	Status          string `json:"status"`
	ActiveIP        string `json:"active_ip"`
	EgressSource    string `json:"egress_source"`
	LeaseAgeSeconds int64  `json:"lease_age_seconds"`
	DirectEgress    bool   `json:"direct_egress"`
}

type readyHealthResponse struct {
	Status       string `json:"status"`
	Tunnel       bool   `json:"tunnel"`
	DirectEgress bool   `json:"direct_egress"`
	EgressSource string `json:"egress_source"`
}

// GetEgress handles GET /health/egress. It returns 200 when a lease is active
// and the egress provider is healthy, 503 otherwise.
func (h *HealthHandler) GetEgress(w http.ResponseWriter, r *http.Request) {
	lease := h.lease()
	healthy := h.providerHealthy(r.Context())
	direct := h.directEgress(lease)
	status := http.StatusServiceUnavailable
	label := "degraded"
	if lease.HasLease && healthy {
		status = http.StatusOK
		label = "ok"
	}
	var age int64
	if lease.HasLease && !lease.AcquiredAt.IsZero() {
		age = int64(h.opts.Now().Sub(lease.AcquiredAt).Seconds())
		if age < 0 {
			age = 0
		}
	}
	writeOperationalJSON(w, status, egressHealthResponse{
		Status:          label,
		ActiveIP:        lease.IP,
		EgressSource:    h.source(lease),
		LeaseAgeSeconds: age,
		DirectEgress:    direct,
	})
}

// GetReady handles GET /health/ready. It returns 200 iff a lease is active,
// egress is not direct, the provider is healthy, and trace verification is
// either disabled or has cached verified trace fields.
func (h *HealthHandler) GetReady(w http.ResponseWriter, r *http.Request) {
	lease := h.lease()
	healthy := h.providerHealthy(r.Context())
	direct := h.directEgress(lease)
	traceOK := !h.opts.WarpVerifyTrace || (lease.TraceChecked && lease.TraceVerified)
	ready := lease.HasLease && !direct && healthy && traceOK
	status := http.StatusServiceUnavailable
	label := "degraded"
	if ready {
		status = http.StatusOK
		label = "ok"
	}
	writeOperationalJSON(w, status, readyHealthResponse{
		Status:       label,
		Tunnel:       lease.HasLease,
		DirectEgress: direct,
		EgressSource: h.source(lease),
	})
}

func (h *HealthHandler) lease() LeaseSnapshot {
	if h.opts.Lease == nil {
		return LeaseSnapshot{}
	}
	return h.opts.Lease()
}

func (h *HealthHandler) providerHealthy(ctx context.Context) bool {
	if h.opts.ProviderHealthy == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, providerHealthTimeout)
	defer cancel()
	return h.opts.ProviderHealthy(ctx)
}

func (h *HealthHandler) directEgress(lease LeaseSnapshot) bool {
	return h.opts.EgressMode != "tun" && (!lease.HasLease || !lease.HasDialer)
}

func (h *HealthHandler) source(lease LeaseSnapshot) string {
	if lease.Source != "" {
		return lease.Source
	}
	if h.opts.EgressSource != "" {
		return h.opts.EgressSource
	}
	return "unknown"
}

func writeOperationalJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
