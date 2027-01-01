package gateway

import (
	"context"
	"encoding/json"
	"io"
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
