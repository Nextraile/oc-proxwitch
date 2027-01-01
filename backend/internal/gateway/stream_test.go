package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rotator/backend/internal/domain"
)

func startGatewayServer(t *testing.T, gw *Gateway) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(gw.Handler())
	t.Cleanup(server.Close)
	return server
}

func TestSSEStreamPassthrough(t *testing.T) {
	const events = "data: {\"n\":1}\n\ndata: [DONE]\n\n"
	upstream, rec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"n\":1}\n\n")
		flusher.Flush()
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		flusher.Flush()
	})
	engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", upstream))
	gw, err := New(engine, Options{
		Upstream:            testUpstreamOptions(),
		ProbeThresholdBytes: 1 << 20,
		MaxRetryBodyBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	server := startGatewayServer(t, gw)

	resp, err := http.Post(server.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"model":"big-pickle","stream":true}`))
	if err != nil {
		t.Fatalf("POST gateway error = %v", err)
	}
	body, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr != nil {
		t.Fatalf("read stream error = %v", readErr)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if string(body) != events {
		t.Fatalf("stream body = %q, want %q", string(body), events)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache", resp.Header.Get("Cache-Control"))
	}
	if resp.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("X-Accel-Buffering = %q, want no", resp.Header.Get("X-Accel-Buffering"))
	}
	if got := len(rec.requests()); got != 1 {
		t.Fatalf("upstream requests = %d, want 1", got)
	}
	if burns := engine.burnsSnapshot(); len(burns) != 0 {
		t.Fatalf("burns = %+v, want none", burns)
	}
}

func TestStream429BeforeFirstChunkRetries_R19(t *testing.T) {
	const events = "data: {\"n\":1}\n\ndata: [DONE]\n\n"
	first, firstRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"quota"}`))
	})
	second, secondRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"n\":1}\n\n")
		flusher.Flush()
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		flusher.Flush()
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
	server := startGatewayServer(t, gw)

	resp, err := http.Post(server.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"model":"big-pickle","stream":true}`))
	if err != nil {
		t.Fatalf("POST gateway error = %v", err)
	}
	body, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr != nil {
		t.Fatalf("read stream error = %v", readErr)
	}
	if resp.StatusCode != http.StatusOK || string(body) != events {
		t.Fatalf("response = %d %q, want 200 %q", resp.StatusCode, string(body), events)
	}
	if got := len(firstRec.requests()); got != 1 {
		t.Fatalf("first backend requests = %d, want 1", got)
	}
	if got := len(secondRec.requests()); got != 1 {
		t.Fatalf("second backend requests = %d, want 1", got)
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonQuotaExceeded {
		t.Fatalf("burns = %+v, want quota_exceeded for 203.0.113.1", burns)
	}
}

func TestStreamMidFailureBurnsIPAndAborts_R19(t *testing.T) {
	first, _ := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Content-Length", "100000")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"n\":1}\n\n")
		flusher.Flush()
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		conn, _, err := hijacker.Hijack()
		if err == nil {
			_ = conn.Close()
		}
	})
	second, secondRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"n\":2}\n\n")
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
	server := startGatewayServer(t, gw)

	resp, err := http.Post(server.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"model":"big-pickle","stream":true}`))
	if err != nil {
		t.Fatalf("POST gateway error = %v", err)
	}
	_, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr == nil {
		t.Fatal("read stream error = nil, want aborted connection error")
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 before mid-stream failure", resp.StatusCode)
	}

	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" {
		t.Fatalf("burns = %+v, want one burn for 203.0.113.1", burns)
	}
	if burns[0].reason != domain.BurnReasonConnectionFailed {
		t.Fatalf("burn reason = %q, want connection_failed", burns[0].reason)
	}
	if got := len(secondRec.requests()); got != 0 {
		t.Fatalf("second backend requests = %d, want 0 after abort", got)
	}
	if waits := engine.waitCount(); waits != 1 {
		t.Fatalf("WaitForLease calls = %d, want 1", waits)
	}
}

func TestStreamFailureMidway_R3(t *testing.T) {
	first, _ := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Content-Length", "100000")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"n\":1}\n\n")
		flusher.Flush()
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		conn, _, err := hijacker.Hijack()
		if err == nil {
			_ = conn.Close()
		}
	})
	second, secondRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"n\":2}\n\n")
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
	server := startGatewayServer(t, gw)

	resp, err := http.Post(server.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"model":"big-pickle","stream":true}`))
	if err != nil {
		t.Fatalf("POST gateway error = %v", err)
	}
	_, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr == nil {
		t.Fatal("read stream error = nil, want aborted connection error")
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 before mid-stream failure", resp.StatusCode)
	}

	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonConnectionFailed {
		t.Fatalf("burns = %+v, want one connection_failed burn for 203.0.113.1", burns)
	}
	starts, finishes, open, log := engine.streamSnapshot()
	if starts != 1 || finishes != 1 || open != 0 {
		t.Fatalf("stream lifecycle = starts %d finishes %d open %d, want 1/1/0", starts, finishes, open)
	}
	if len(log) != 3 || log[0] != "start" || log[1] != "finish" || log[2] != "burn" {
		t.Fatalf("stream/burn order = %v, want [start finish burn]", log)
	}
	if got := len(secondRec.requests()); got != 0 {
		t.Fatalf("second backend requests = %d, want 0 after abort", got)
	}
}
