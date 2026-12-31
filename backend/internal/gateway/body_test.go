package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rotator/backend/internal/domain"
)

func TestBodyBelowProbeThresholdNoProbeBufferedRetry_R21(t *testing.T) {
	content := strings.Repeat("x", 60000)
	body := `{"model":"big-pickle","messages":[{"role":"user","content":"` + content + `"}],"stream":false}`
	if len(body) >= 102400 {
		t.Fatalf("test body length = %d, want below probe threshold", len(body))
	}

	first, firstRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"quota"}`))
	})
	second, secondRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	engine := newScriptedEngine(
		leaseForServer(t, "203.0.113.1", first),
		leaseForServer(t, "203.0.113.2", second),
	)
	gw, err := New(engine, Options{Upstream: testUpstreamOptions()})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK || res.Body.String() != `{"ok":true}` {
		t.Fatalf("response = %d %q, want 200 retry response", res.Code, res.Body.String())
	}
	firstReqs := firstRec.requests()
	if len(firstReqs) != 1 {
		t.Fatalf("first candidate requests = %d, want direct body without probe", len(firstReqs))
	}
	if firstReqs[0].Body != body {
		t.Fatalf("first candidate body length = %d, want original body", len(firstReqs[0].Body))
	}
	secondReqs := secondRec.requests()
	if len(secondReqs) != 1 || secondReqs[0].Body != body {
		t.Fatalf("second candidate requests = %d (body equal=%v), want buffered body retry",
			len(secondReqs), len(secondReqs) == 1 && secondReqs[0].Body == body)
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonQuotaExceeded {
		t.Fatalf("burns = %+v, want quota_exceeded for 203.0.113.1", burns)
	}
}

func TestBodyAtProbeThresholdProbesThenBuffersRetry_R20_R21(t *testing.T) {
	prefix := `{"model":"big-pickle","messages":[{"role":"user","content":"`
	suffix := `"}],"stream":false}`
	pad := 102400 - len(prefix) - len(suffix)
	if pad < 0 {
		t.Fatal("prefix and suffix exceed probe threshold")
	}
	body := prefix + strings.Repeat("x", pad) + suffix
	if len(body) != 102400 {
		t.Fatalf("test body length = %d, want 102400", len(body))
	}

	first, firstRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, call int) {
		w.Header().Set("Content-Type", "application/json")
		if call == 1 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"probe":"ok"}`))
			return
		}
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"quota"}`))
	})
	second, secondRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, call int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if call == 1 {
			_, _ = w.Write([]byte(`{"probe":"ok"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	engine := newScriptedEngine(
		leaseForServer(t, "203.0.113.1", first),
		leaseForServer(t, "203.0.113.2", second),
	)
	gw, err := New(engine, Options{Upstream: testUpstreamOptions()})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK || res.Body.String() != `{"ok":true}` {
		t.Fatalf("response = %d %q, want 200 retry response", res.Code, res.Body.String())
	}
	firstReqs := firstRec.requests()
	if len(firstReqs) != 2 {
		t.Fatalf("first candidate requests = %d, want probe then body", len(firstReqs))
	}
	assertProbeRequest(t, firstReqs[0], "/chat/completions", "big-pickle", "messages")
	if firstReqs[1].Body != body {
		t.Fatalf("first candidate body length = %d, want 102400", len(firstReqs[1].Body))
	}
	secondReqs := secondRec.requests()
	if len(secondReqs) != 2 {
		t.Fatalf("second candidate requests = %d, want probe then retried body", len(secondReqs))
	}
	assertProbeRequest(t, secondReqs[0], "/chat/completions", "big-pickle", "messages")
	if secondReqs[1].Body != body {
		t.Fatalf("retried body length = %d, want 102400", len(secondReqs[1].Body))
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonQuotaExceeded {
		t.Fatalf("burns = %+v, want quota_exceeded for 203.0.113.1", burns)
	}
}

func TestBodyBufferingLimit_R21(t *testing.T) {
	content := strings.Repeat("x", 10485760)
	body := `{"model":"big-pickle","messages":[{"role":"user","content":"` + content + `"}],"stream":false}`
	if len(body) <= 10485760 {
		t.Fatalf("test body length = %d, want above R21 limit", len(body))
	}

	first, firstRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, call int) {
		w.Header().Set("Content-Type", "application/json")
		if call == 1 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"probe":"ok"}`))
			return
		}
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"quota"}`))
	})
	second, secondRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	engine := newScriptedEngine(
		leaseForServer(t, "203.0.113.1", first),
		leaseForServer(t, "203.0.113.2", second),
	)
	gw, err := New(engine, Options{Upstream: testUpstreamOptions()})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 without body retry, body=%s", res.Code, res.Body.String())
	}
	if res.Header().Get("Retry-After") != "1" {
		t.Fatalf("Retry-After = %q, want 1", res.Header().Get("Retry-After"))
	}
	firstReqs := firstRec.requests()
	if len(firstReqs) != 2 {
		t.Fatalf("first candidate requests = %d, want probe then body", len(firstReqs))
	}
	assertProbeRequest(t, firstReqs[0], "/chat/completions", "big-pickle", "messages")
	if len(firstReqs[1].Body) != len(body) {
		t.Fatalf("streamed body length = %d, want %d", len(firstReqs[1].Body), len(body))
	}
	if got := len(secondRec.requests()); got != 0 {
		t.Fatalf("second candidate requests = %d, want 0 (no buffered body retry)", got)
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonQuotaExceeded {
		t.Fatalf("burns = %+v, want one quota_exceeded burn for 203.0.113.1", burns)
	}
	if waits := engine.waitCount(); waits != 1 {
		t.Fatalf("WaitForLease calls = %d, want 1", waits)
	}
}
