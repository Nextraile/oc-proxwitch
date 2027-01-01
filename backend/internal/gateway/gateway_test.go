package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/rotation"
)

type fakeEngine struct {
	mu       sync.Mutex
	ip       string
	leases   int
	burned   []domain.BurnReason
	burnedIP []string
}

func (f *fakeEngine) WaitForLease(_ context.Context, _ time.Duration) (rotation.Lease, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.leases++
	return rotation.Lease{IP: f.ip}, nil
}

func (f *fakeEngine) BurnAndRotateAsync(_ context.Context, ip string, reason domain.BurnReason) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.burned = append(f.burned, reason)
	f.burnedIP = append(f.burnedIP, ip)
	f.ip = "203.0.113.99"
	return nil
}

func (f *fakeEngine) StreamStarted()  {}
func (f *fakeEngine) StreamFinished() {}

func TestGatewayForwardsWithContractHeadersAndProbe_R20(t *testing.T) {
	var mu sync.Mutex
	var requests []map[string]any
	var bodies []string
	var authHeader string
	var apiKeyHeader string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		mu.Lock()
		requests = append(requests, payload)
		bodies = append(bodies, string(body))
		authHeader = r.Header.Get("Authorization")
		apiKeyHeader = r.Header.Get("x-api-key")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer upstream.Close()

	engine := &fakeEngine{ip: "203.0.113.1"}
	gw, err := New(engine, Options{
		Upstream: UpstreamOptions{
			BaseURL:      upstream.URL + "/v1",
			AnthropicURL: upstream.URL + "/v1/messages",
		},
		ProbeThresholdBytes: 10,
		MaxRetryBodyBytes:   1024,
		EgressMode:          "tun",
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	body := `{"model":"big-pickle","messages":[{"role":"user","content":"hello"}],"stream":false}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 2 {
		t.Fatalf("upstream requests = %d, want probe + body", len(requests))
	}
	if requests[0]["model"] != "big-pickle" || requests[0]["stream"] != false || requests[0]["max_tokens"] != float64(1) {
		t.Fatalf("probe payload = %#v", requests[0])
	}
	if bodies[1] != body {
		t.Fatalf("body payload = %q, want original", bodies[1])
	}
	if authHeader != "Bearer public" {
		t.Fatalf("Authorization = %q", authHeader)
	}
	if apiKeyHeader != "" {
		t.Fatalf("x-api-key = %q, want empty for chat", apiKeyHeader)
	}
}

func TestGatewayRetries429AndBurns_R19(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		calls++
		call := calls
		mu.Unlock()
		if call == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer upstream.Close()

	engine := &fakeEngine{ip: "203.0.113.1"}
	gw, err := New(engine, Options{
		Upstream:            UpstreamOptions{BaseURL: upstream.URL + "/v1"},
		MaxRetries:          2,
		ProbeThresholdBytes: 1024,
		MaxRetryBodyBytes:   1024,
		EgressMode:          "tun",
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"big-pickle"}`))
	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	if calls != 2 {
		t.Fatalf("upstream calls = %d, want 2", calls)
	}
	mu.Unlock()
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if len(engine.burned) != 1 || engine.burned[0] != domain.BurnReasonQuotaExceeded {
		t.Fatalf("burned = %+v, want one quota_exceeded", engine.burned)
	}
	if engine.burnedIP[0] != "203.0.113.1" {
		t.Fatalf("burned ip = %q", engine.burnedIP[0])
	}
}

func TestFailClosedOutbound_A6(t *testing.T) {
	upstream, upstreamRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	engine := newScriptedEngine(rotation.Lease{IP: "203.0.113.1", Source: "warp"})
	var logs bytes.Buffer
	gw, err := New(engine, Options{
		Upstream:            UpstreamOptions{BaseURL: upstream.URL + "/v1"},
		EgressMode:          "proxy",
		EgressSource:        "manual",
		MaxRetries:          3,
		ProbeThresholdBytes: 10,
		MaxRetryBodyBytes:   1 << 20,
		Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{
			Level: slog.LevelError,
		})),
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	body := `{"model":"big-pickle","messages":[{"role":"user","content":"hello"}],"stream":false}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer secret-token-marker")
	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
	if got, want := rec.Body.String(), `{"error":"no outbound proxy configured; refusing direct egress"}`; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if got := len(upstreamRec.requests()); got != 0 {
		t.Fatalf("upstream requests = %d, want 0 (no direct egress, no probe)", got)
	}
	if burns := engine.burnsSnapshot(); len(burns) != 0 {
		t.Fatalf("burns = %+v, want none", burns)
	}
	if waits := engine.waitCount(); waits != 1 {
		t.Fatalf("WaitForLease calls = %d, want 1 (no retry)", waits)
	}
	text := logs.String()
	for _, want := range []string{"level=ERROR", "endpoint=/v1/chat/completions", "lease_source=warp"} {
		if !strings.Contains(text, want) {
			t.Fatalf("logs = %q, want substring %q", text, want)
		}
	}
	for _, sensitive := range []string{"secret-token-marker", "Authorization"} {
		if strings.Contains(text, sensitive) {
			t.Fatalf("logs contain sensitive field %q: %q", sensitive, text)
		}
	}
}

func TestFailClosedOutboundTun_A6(t *testing.T) {
	upstream, upstreamRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	engine := newScriptedEngine(rotation.Lease{IP: "203.0.113.1"})
	gw, err := New(engine, Options{
		Upstream:            UpstreamOptions{BaseURL: upstream.URL + "/v1"},
		EgressMode:          "tun",
		ProbeThresholdBytes: 1 << 20,
		MaxRetryBodyBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
		strings.NewReader(`{"model":"big-pickle","messages":[{"role":"user","content":"hello"}],"stream":false}`))
	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || rec.Body.String() != `{"ok":true}` {
		t.Fatalf("response = %d %q, want 200 {\"ok\":true}", rec.Code, rec.Body.String())
	}
	if got := len(upstreamRec.requests()); got != 1 {
		t.Fatalf("upstream requests = %d, want 1", got)
	}
	if burns := engine.burnsSnapshot(); len(burns) != 0 {
		t.Fatalf("burns = %+v, want none", burns)
	}
}
