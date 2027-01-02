package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/rotation"
)

func TestRetryLoopBounded_R19(t *testing.T) {
	ips := []string{"203.0.113.1", "203.0.113.2", "203.0.113.3"}
	var leases []rotation.Lease
	var servers []*upstreamRecorder
	for _, ip := range ips {
		srv, rec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"quota"}`))
		})
		servers = append(servers, rec)
		leases = append(leases, leaseForServer(t, ip, srv))
	}

	engine := newScriptedEngine(leases...)
	gw, err := New(engine, Options{
		Upstream:            testUpstreamOptions(),
		MaxRetries:          3,
		ProbeThresholdBytes: 1 << 20,
		MaxRetryBodyBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"big-pickle"}`))
	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503, body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("Retry-After = %q, want 1", rec.Header().Get("Retry-After"))
	}
	if waits := engine.waitCount(); waits != 3 {
		t.Fatalf("WaitForLease calls = %d, want 3 (bounded by GATEWAY_MAX_RETRIES)", waits)
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 3 {
		t.Fatalf("burns = %+v, want 3", burns)
	}
	for i, burn := range burns {
		if burn.ip != fmt.Sprintf("203.0.113.%d", i+1) || burn.reason != domain.BurnReasonQuotaExceeded {
			t.Fatalf("burn[%d] = %+v, want IP 203.0.113.%d quota_exceeded", i, burn, i+1)
		}
	}
	for i, server := range servers {
		if got := len(server.requests()); got != 1 {
			t.Fatalf("lease %d backend requests = %d, want 1", i+1, got)
		}
	}
}

func TestRetryLoopBurnsBetweenIterations_R19(t *testing.T) {
	body := `{"model":"big-pickle","messages":[{"role":"user","content":"hello"}]}`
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
	gw, err := New(engine, Options{
		Upstream:            testUpstreamOptions(),
		MaxRetries:          3,
		ProbeThresholdBytes: 1 << 20,
		MaxRetryBodyBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || rec.Body.String() != `{"ok":true}` {
		t.Fatalf("response = %d %q, want 200 {\"ok\":true}", rec.Code, rec.Body.String())
	}
	if waits := engine.waitCount(); waits != 2 {
		t.Fatalf("WaitForLease calls = %d, want 2", waits)
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonQuotaExceeded {
		t.Fatalf("burns = %+v, want one quota_exceeded burn for 203.0.113.1", burns)
	}
	firstReqs := firstRec.requests()
	secondReqs := secondRec.requests()
	if len(firstReqs) != 1 || len(secondReqs) != 1 {
		t.Fatalf("backend request counts = %d, %d, want 1, 1", len(firstReqs), len(secondReqs))
	}
	if firstReqs[0].Body != body || secondReqs[0].Body != body {
		t.Fatalf("buffered body not resent unchanged: first=%q second=%q", firstReqs[0].Body, secondReqs[0].Body)
	}
}

func TestRetryLoopNoLeaseReturns503_R17(t *testing.T) {
	engine := newScriptedEngine()
	engine.waitErr = rotation.ErrNoLease
	gw, err := New(engine, Options{
		Upstream:            testUpstreamOptions(),
		ProbeThresholdBytes: 1 << 20,
		MaxRetryBodyBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"big-pickle"}`))
	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("Retry-After = %q, want 1", rec.Header().Get("Retry-After"))
	}
	if waits := engine.waitCount(); waits != 1 {
		t.Fatalf("WaitForLease calls = %d, want 1", waits)
	}
	if burns := engine.burnsSnapshot(); len(burns) != 0 {
		t.Fatalf("burns = %+v, want none", burns)
	}
}

func TestGatewayStopsRetryingWhenBurnFails_R19_R22(t *testing.T) {
	cases := []struct {
		name    string
		burnErr error
	}{
		{name: "failure cooldown", burnErr: rotation.ErrFailureCooldown},
		{name: "stream wait timeout", burnErr: rotation.ErrStreamWaitTimeout},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			upstream, upstreamRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":"quota"}`))
			})
			engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", upstream))
			engine.burnErr = tc.burnErr
			gw, err := New(engine, Options{
				Upstream:            testUpstreamOptions(),
				MaxRetries:          5,
				ProbeThresholdBytes: 1 << 20,
				MaxRetryBodyBytes:   1 << 20,
			})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}

			res := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"big-pickle"}`))
			gw.ServeHTTP(res, req)

			if res.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503", res.Code)
			}
			if got := len(upstreamRec.requests()); got != 1 {
				t.Fatalf("upstream requests = %d, want 1 (stop after failed burn/rotation)", got)
			}
			if waits := engine.waitCount(); waits != 1 {
				t.Fatalf("WaitForLease calls = %d, want 1 (no same-lease retry after burn failure)", waits)
			}
		})
	}
}

func timeoutTestOptions(probeThreshold int64) Options {
	return Options{
		Upstream:            testUpstreamOptions(),
		MaxRetries:          3,
		ProbeThresholdBytes: probeThreshold,
		MaxRetryBodyBytes:   1 << 20,
		UpstreamTimeout:     25 * time.Millisecond,
		TimeoutRetryMax:     2,
		TimeoutBackoffBase:  time.Millisecond,
		TimeoutBackoffMax:   2 * time.Millisecond,
	}
}

func refusedLease(ip string, dials *int32) rotation.Lease {
	return rotation.Lease{
		IP: ip,
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			atomic.AddInt32(dials, 1)
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
		},
	}
}

func TestTimeoutRetriedSameIPThenSuccess_R16_R19(t *testing.T) {
	const body = `{"model":"big-pickle","messages":[{"role":"user","content":"hello"}],"stream":false}`
	srv, rec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, call int) {
		if call == 1 {
			time.Sleep(100 * time.Millisecond)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", srv))
	gw, err := New(engine, timeoutTestOptions(1<<20))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK || res.Body.String() != `{"ok":true}` {
		t.Fatalf("response = %d %q, want 200 success after same-IP timeout retry", res.Code, res.Body.String())
	}
	reqs := rec.requests()
	if len(reqs) != 2 {
		t.Fatalf("backend requests = %d, want initial timeout + one same-IP retry", len(reqs))
	}
	if reqs[0].Body != body || reqs[1].Body != body {
		t.Fatalf("buffered body not resent on same-IP timeout retry")
	}
	if waits := engine.waitCount(); waits != 1 {
		t.Fatalf("WaitForLease calls = %d, want 1 (same lease retried)", waits)
	}
	if burns := engine.burnsSnapshot(); len(burns) != 0 {
		t.Fatalf("burns = %+v, want none after successful timeout retry", burns)
	}
}

func TestTimeoutRetriesExhaustedBurnsAndCountsOnce_R16_R19(t *testing.T) {
	const body = `{"model":"big-pickle","messages":[{"role":"user","content":"hello"}],"stream":false}`
	slow, slowRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		time.Sleep(100 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"slow":true}`))
	})
	fast, fastRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"fast":true}`))
	})
	engine := newScriptedEngine(
		leaseForServer(t, "203.0.113.1", slow),
		leaseForServer(t, "203.0.113.2", fast),
	)
	gw, err := New(engine, timeoutTestOptions(1<<20))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK || res.Body.String() != `{"fast":true}` {
		t.Fatalf("response = %d %q, want 200 from next candidate", res.Code, res.Body.String())
	}
	if got := len(slowRec.requests()); got != 3 {
		t.Fatalf("slow backend requests = %d, want 1 + TIMEOUT_RETRY_MAX(2)", got)
	}
	if got := len(fastRec.requests()); got != 1 {
		t.Fatalf("fast backend requests = %d, want 1", got)
	}
	if waits := engine.waitCount(); waits != 2 {
		t.Fatalf("WaitForLease calls = %d, want 2 (exhausted timeout is one candidate attempt)", waits)
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonTimeout {
		t.Fatalf("burns = %+v, want one timeout burn for 203.0.113.1", burns)
	}
}

func TestRetryLoopBoundCountsTimeoutRetries_R16_R19(t *testing.T) {
	slowA, recA := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	})
	slowB, recB := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	})
	opts := timeoutTestOptions(1 << 20)
	opts.MaxRetries = 2
	opts.TimeoutRetryMax = 1
	engine := newScriptedEngine(
		leaseForServer(t, "203.0.113.1", slowA),
		leaseForServer(t, "203.0.113.2", slowB),
	)
	gw, err := New(engine, opts)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"big-pickle"}`))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", res.Code)
	}
	if got := len(recA.requests()); got != 2 {
		t.Fatalf("candidate A requests = %d, want 1 + TimeoutRetryMax", got)
	}
	if got := len(recB.requests()); got != 2 {
		t.Fatalf("candidate B requests = %d, want 1 + TimeoutRetryMax", got)
	}
	if waits := engine.waitCount(); waits != 2 {
		t.Fatalf("WaitForLease calls = %d, want GATEWAY_MAX_RETRIES=2 candidates", waits)
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 2 {
		t.Fatalf("burns = %+v, want 2 timeout burns", burns)
	}
	for i, burn := range burns {
		if burn.reason != domain.BurnReasonTimeout {
			t.Fatalf("burns[%d] = %+v, want reason timeout", i, burn)
		}
	}
}

func TestNonTimeoutErrorsDoNotRetrySameIP_R16_R19(t *testing.T) {
	t.Run("429 burns after one body send", func(t *testing.T) {
		first, firstRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"quota"}`))
		})
		second, secondRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		})
		opts := timeoutTestOptions(1 << 20)
		opts.MaxRetries = 2
		engine := newScriptedEngine(
			leaseForServer(t, "203.0.113.1", first),
			leaseForServer(t, "203.0.113.2", second),
		)
		gw, err := New(engine, opts)
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		res := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"big-pickle"}`))
		gw.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", res.Code)
		}
		if got := len(firstRec.requests()); got != 1 {
			t.Fatalf("429 candidate requests = %d, want 1 (no same-IP retry)", got)
		}
		if got := len(secondRec.requests()); got != 1 {
			t.Fatalf("second candidate requests = %d, want 1", got)
		}
		burns := engine.burnsSnapshot()
		if len(burns) != 1 || burns[0].reason != domain.BurnReasonQuotaExceeded {
			t.Fatalf("burns = %+v, want one quota burn", burns)
		}
	})

	t.Run("connection_failed does not retry same IP", func(t *testing.T) {
		var dialsA, dialsB int32
		opts := timeoutTestOptions(1 << 20)
		opts.MaxRetries = 2
		engine := newScriptedEngine(
			refusedLease("203.0.113.1", &dialsA),
			refusedLease("203.0.113.2", &dialsB),
		)
		gw, err := New(engine, opts)
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		res := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"big-pickle"}`))
		gw.ServeHTTP(res, req)
		if res.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", res.Code)
		}
		if got := atomic.LoadInt32(&dialsA); got != 1 {
			t.Fatalf("candidate A dials = %d, want 1 (no same-IP retry)", got)
		}
		if got := atomic.LoadInt32(&dialsB); got != 1 {
			t.Fatalf("candidate B dials = %d, want 1 (no same-IP retry)", got)
		}
		if waits := engine.waitCount(); waits != 2 {
			t.Fatalf("WaitForLease calls = %d, want 2", waits)
		}
		burns := engine.burnsSnapshot()
		if len(burns) != 2 {
			t.Fatalf("burns = %+v, want 2 connection_failed burns", burns)
		}
		for i, burn := range burns {
			if burn.reason != domain.BurnReasonConnectionFailed {
				t.Fatalf("burns[%d] = %+v, want connection_failed", i, burn)
			}
		}
	})
}

func TestGatewayLogsUpstreamErrorOncePerCandidate(t *testing.T) {
	const upstreamErrText = "tls: server selected unsupported group"
	const secretBody = `{"model":"big-pickle","messages":[{"role":"user","content":"secret-body-marker"}]}`
	var logs bytes.Buffer
	opts := timeoutTestOptions(1 << 20)
	opts.MaxRetries = 2
	opts.Logger = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn}))

	errLease := func(ip string, calls *int32) rotation.Lease {
		return rotation.Lease{
			IP: ip,
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				atomic.AddInt32(calls, 1)
				return nil, errors.New(upstreamErrText)
			},
		}
	}
	var callsA, callsB int32
	engine := newScriptedEngine(
		errLease("203.0.113.11", &callsA),
		errLease("203.0.113.12", &callsB),
	)
	gw, err := New(engine, opts)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(secretBody))
	req.Header.Set("Authorization", "Bearer secret-token-marker")
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", res.Code)
	}
	text := logs.String()
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != 2 {
		t.Fatalf("log lines = %d, want one per failed candidate (2):\n%s", len(lines), text)
	}
	for i, wantIP := range []string{"203.0.113.11", "203.0.113.12"} {
		line := lines[i]
		for _, want := range []string{
			"gateway upstream attempt failed",
			"ip=" + wantIP,
			"family=chat",
			"reason=tls_failed",
			upstreamErrText,
		} {
			if !strings.Contains(line, want) {
				t.Fatalf("log line %d = %q, want substring %q", i, line, want)
			}
		}
	}
	for _, sensitive := range []string{"secret-token-marker", "secret-body-marker", "Authorization"} {
		if strings.Contains(text, sensitive) {
			t.Fatalf("logs contain sensitive field %q:\n%s", sensitive, text)
		}
	}
}

func TestProbeTimeoutRetriedSameIP_R16_R20(t *testing.T) {
	const original = `{"model":"big-pickle","messages":[{"role":"user","content":"hello"}],"stream":false}`
	srv, rec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, call int) {
		if call == 1 {
			time.Sleep(100 * time.Millisecond)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", srv))
	gw, err := New(engine, timeoutTestOptions(16))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(original))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", res.Code, res.Body.String())
	}
	reqs := rec.requests()
	if len(reqs) != 3 {
		t.Fatalf("backend requests = %d, want timed-out probe + retried probe + body", len(reqs))
	}
	assertProbeRequest(t, reqs[0], "/chat/completions", "big-pickle", "messages")
	assertProbeRequest(t, reqs[1], "/chat/completions", "big-pickle", "messages")
	if reqs[2].Body != original {
		t.Fatalf("body request = %q, want original body", reqs[2].Body)
	}
	if waits := engine.waitCount(); waits != 1 {
		t.Fatalf("WaitForLease calls = %d, want 1", waits)
	}
	if burns := engine.burnsSnapshot(); len(burns) != 0 {
		t.Fatalf("burns = %+v, want none after probe timeout retry success", burns)
	}
}

func TestProbeTimeoutExhaustedBurns_R16_R20(t *testing.T) {
	const original = `{"model":"big-pickle","messages":[{"role":"user","content":"hello"}],"stream":false}`
	slow, slowRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	})
	fast, fastRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	engine := newScriptedEngine(
		leaseForServer(t, "203.0.113.1", slow),
		leaseForServer(t, "203.0.113.2", fast),
	)
	gw, err := New(engine, timeoutTestOptions(16))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(original))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 from next candidate, body=%s", res.Code, res.Body.String())
	}
	if got := len(slowRec.requests()); got != 3 {
		t.Fatalf("slow candidate requests = %d, want 1 + TimeoutRetryMax probe attempts", got)
	}
	fastReqs := fastRec.requests()
	if len(fastReqs) != 2 {
		t.Fatalf("fast candidate requests = %d, want probe + body", len(fastReqs))
	}
	assertProbeRequest(t, fastReqs[0], "/chat/completions", "big-pickle", "messages")
	if fastReqs[1].Body != original {
		t.Fatalf("fast candidate body = %q, want original", fastReqs[1].Body)
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonTimeout {
		t.Fatalf("burns = %+v, want one timeout burn for 203.0.113.1", burns)
	}
	if waits := engine.waitCount(); waits != 2 {
		t.Fatalf("WaitForLease calls = %d, want 2", waits)
	}
}

func TestOverflowBodyTimeoutNoSameIPRetry_R16_R21(t *testing.T) {
	pad := strings.Repeat("x", 300)
	body := `{"model":"big-pickle","messages":[{"role":"user","content":"` + pad + `"}],"stream":false}`
	slow, slowRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, call int) {
		if call == 1 || call == 3 {
			time.Sleep(100 * time.Millisecond)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"probe":"ok"}`))
	})
	second, secondRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	opts := timeoutTestOptions(16)
	opts.MaxRetryBodyBytes = 100
	engine := newScriptedEngine(
		leaseForServer(t, "203.0.113.1", slow),
		leaseForServer(t, "203.0.113.2", second),
	)
	gw, err := New(engine, opts)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 (overflow body not replayed), body=%s", res.Code, res.Body.String())
	}
	reqs := slowRec.requests()
	if len(reqs) != 3 {
		t.Fatalf("first candidate requests = %d, want timed-out probe + retried probe + one body", len(reqs))
	}
	assertProbeRequest(t, reqs[0], "/chat/completions", "big-pickle", "messages")
	assertProbeRequest(t, reqs[1], "/chat/completions", "big-pickle", "messages")
	if reqs[2].Body != body {
		t.Fatalf("overflow body request mismatch: got len %d want len %d", len(reqs[2].Body), len(body))
	}
	if got := len(secondRec.requests()); got != 0 {
		t.Fatalf("second candidate requests = %d, want 0 after overflow body timeout", got)
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonTimeout {
		t.Fatalf("burns = %+v, want one timeout burn for 203.0.113.1", burns)
	}
	if waits := engine.waitCount(); waits != 1 {
		t.Fatalf("WaitForLease calls = %d, want 1", waits)
	}
}
