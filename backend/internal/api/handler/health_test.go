package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"rotator/backend/internal/api/handler"
)

func healthHandler(
	snapshot handler.LeaseSnapshot,
	healthy func(context.Context) bool,
	opts handler.HealthOptions,
) *handler.HealthHandler {
	opts.Lease = func() handler.LeaseSnapshot { return snapshot }
	opts.ProviderHealthy = healthy
	return handler.NewHealthHandler(opts)
}

func doHealthRequest(t *testing.T, h http.HandlerFunc, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestHealthEgressOK_A5(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 30, 0, time.UTC)
	h := healthHandler(handler.LeaseSnapshot{
		IP:         "203.0.113.5",
		Source:     "warp",
		AcquiredAt: now.Add(-30 * time.Second),
		HasLease:   true,
		HasDialer:  true,
	}, func(context.Context) bool { return true }, handler.HealthOptions{
		EgressSource: "warp",
		EgressMode:   "proxy",
		Now:          func() time.Time { return now },
	})
	rec := doHealthRequest(t, h.GetEgress, "/health/egress")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	var body struct {
		Status          string `json:"status"`
		ActiveIP        string `json:"active_ip"`
		EgressSource    string `json:"egress_source"`
		LeaseAgeSeconds int64  `json:"lease_age_seconds"`
		DirectEgress    bool   `json:"direct_egress"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "ok" || body.ActiveIP != "203.0.113.5" || body.EgressSource != "warp" ||
		body.LeaseAgeSeconds != 30 || body.DirectEgress {
		t.Fatalf("body = %+v, want ok/203.0.113.5/warp/30/non-direct", body)
	}
}

func TestHealthEgressNoLease_A5(t *testing.T) {
	h := healthHandler(handler.LeaseSnapshot{}, func(context.Context) bool { return true }, handler.HealthOptions{
		EgressSource: "manual",
		EgressMode:   "proxy",
	})
	rec := doHealthRequest(t, h.GetEgress, "/health/egress")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Status       string `json:"status"`
		ActiveIP     string `json:"active_ip"`
		EgressSource string `json:"egress_source"`
		DirectEgress bool   `json:"direct_egress"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "degraded" || body.ActiveIP != "" || body.EgressSource != "manual" || !body.DirectEgress {
		t.Fatalf("body = %+v, want degraded/no active ip/manual/direct", body)
	}
}

func TestHealthEgressProviderUnhealthy_A5(t *testing.T) {
	h := healthHandler(handler.LeaseSnapshot{
		IP:        "203.0.113.5",
		Source:    "manual",
		HasLease:  true,
		HasDialer: true,
	}, func(context.Context) bool { return false }, handler.HealthOptions{
		EgressSource: "manual",
		EgressMode:   "proxy",
	})
	rec := doHealthRequest(t, h.GetEgress, "/health/egress")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", rec.Code, rec.Body.String())
	}
}

func activeLease() handler.LeaseSnapshot {
	return handler.LeaseSnapshot{
		IP:        "203.0.113.5",
		Source:    "warp",
		HasLease:  true,
		HasDialer: true,
	}
}

func TestHealthReadyOK_A5(t *testing.T) {
	h := healthHandler(activeLease(), func(context.Context) bool { return true }, handler.HealthOptions{
		EgressSource: "warp",
		EgressMode:   "proxy",
	})
	rec := doHealthRequest(t, h.GetReady, "/health/ready")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Status       string `json:"status"`
		Tunnel       bool   `json:"tunnel"`
		DirectEgress bool   `json:"direct_egress"`
		EgressSource string `json:"egress_source"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "ok" || !body.Tunnel || body.DirectEgress || body.EgressSource != "warp" {
		t.Fatalf("body = %+v, want ok/tunnel/non-direct/warp", body)
	}
}

func TestHealthReadyDirect_A5(t *testing.T) {
	h := healthHandler(handler.LeaseSnapshot{
		IP:        "203.0.113.5",
		Source:    "manual",
		HasLease:  true,
		HasDialer: false,
	}, func(context.Context) bool { return true }, handler.HealthOptions{
		EgressSource: "manual",
		EgressMode:   "proxy",
	})
	rec := doHealthRequest(t, h.GetReady, "/health/ready")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Status       string `json:"status"`
		DirectEgress bool   `json:"direct_egress"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "degraded" || !body.DirectEgress {
		t.Fatalf("body = %+v, want degraded/direct", body)
	}
}

func TestHealthReadyTraceDisabled_A5(t *testing.T) {
	h := healthHandler(activeLease(), func(context.Context) bool { return true }, handler.HealthOptions{
		EgressSource: "warp",
		EgressMode:   "proxy",
	})
	rec := doHealthRequest(t, h.GetReady, "/health/ready")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 with trace disabled: %s", rec.Code, rec.Body.String())
	}
}

func TestHealthReadyTraceRequiredMissing_A5(t *testing.T) {
	cases := []struct {
		name     string
		checked  bool
		verified bool
		want     int
	}{
		{name: "missing both", checked: false, verified: false, want: http.StatusServiceUnavailable},
		{name: "checked not verified", checked: true, verified: false, want: http.StatusServiceUnavailable},
		{name: "verified not checked", checked: false, verified: true, want: http.StatusServiceUnavailable},
		{name: "verified", checked: true, verified: true, want: http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := activeLease()
			snapshot.TraceChecked = tc.checked
			snapshot.TraceVerified = tc.verified
			h := healthHandler(snapshot, func(context.Context) bool { return true }, handler.HealthOptions{
				EgressSource:    "warp",
				EgressMode:      "proxy",
				WarpVerifyTrace: true,
			})
			rec := doHealthRequest(t, h.GetReady, "/health/ready")
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestHealthReadyCachedTraceNoExternalCall_A5(t *testing.T) {
	snapshot := activeLease()
	snapshot.TraceChecked = true
	snapshot.TraceVerified = true
	calls := 0
	var deadline bool
	h := healthHandler(snapshot, func(ctx context.Context) bool {
		calls++
		_, deadline = ctx.Deadline()
		return true
	}, handler.HealthOptions{
		EgressSource:    "warp",
		EgressMode:      "proxy",
		WarpVerifyTrace: true,
	})
	rec := doHealthRequest(t, h.GetReady, "/health/ready")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 from cached trace fields: %s", rec.Code, rec.Body.String())
	}
	if calls != 1 {
		t.Fatalf("ProviderHealthy calls = %d, want 1", calls)
	}
	if !deadline {
		t.Fatal("ProviderHealthy context has no deadline; want bounded provider health")
	}
}

func TestHealthReadyProviderUnhealthy_A5(t *testing.T) {
	h := healthHandler(activeLease(), func(context.Context) bool { return false }, handler.HealthOptions{
		EgressSource: "warp",
		EgressMode:   "proxy",
	})
	rec := doHealthRequest(t, h.GetReady, "/health/ready")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", rec.Code, rec.Body.String())
	}
}
