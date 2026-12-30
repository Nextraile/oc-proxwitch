package sse

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"rotator/backend/internal/api/middleware"
	"rotator/backend/internal/observability"
)

func TestWriteEventPlainJSON(t *testing.T) {
	var out strings.Builder
	if err := writeEvent(&out, "rotation.succeeded", map[string]any{
		"id":       "rotation-1",
		"new-ip":   "203.0.113.50",
		"attempts": 2,
	}); err != nil {
		t.Fatalf("writeEvent() error = %v", err)
	}
	want := "event: rotation.succeeded\n" +
		"data: {\"attempts\":2,\"id\":\"rotation-1\",\"new-ip\":\"203.0.113.50\"}\n\n"
	if out.String() != want {
		t.Fatalf("writeEvent() = %q, want %q", out.String(), want)
	}
}

func TestHandlerStreamsEventsHeartbeatAndCORS(t *testing.T) {
	bus := observability.NewEventBus()
	hub, err := NewHub(bus, Options{HeartbeatInterval: 20 * time.Millisecond})
	if err != nil {
		t.Fatalf("NewHub() error = %v", err)
	}
	defer hub.Close()
	fixedNow := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	handler := NewHandler(hub, HandlerOptions{Now: func() time.Time { return fixedNow }})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	wrapped := middleware.Logging(logger)(middleware.CORS([]string{"http://localhost:5173"})(handler))

	server := httptest.NewServer(wrapped)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v1/events", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	req.Header.Set("Origin", "http://localhost:5173")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET events error = %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("events status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want allowed origin", got)
	}

	bus.Publish(observability.Event{
		Name: "rotation.started",
		Data: map[string]any{"id": "rotation-1", "trigger": "manual"},
	})

	scanner := bufio.NewScanner(resp.Body)
	var (
		currentName    string
		currentData    string
		sawEvent       bool
		sawHeartbeat   bool
		eventPayload   map[string]any
		heartbeatStamp string
	)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			currentName = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			currentData = strings.TrimPrefix(line, "data: ")
		case line == "" && currentName != "":
			var payload map[string]any
			if err := json.Unmarshal([]byte(currentData), &payload); err != nil {
				t.Fatalf("event %q data is not plain JSON: %v (%q)", currentName, err, currentData)
			}
			switch currentName {
			case "rotation.started":
				if _, wrapped := payload["data"]; wrapped {
					t.Fatalf("payload is JSON:API envelope: %v", payload)
				}
				if payload["id"] != "rotation-1" || payload["trigger"] != "manual" {
					t.Fatalf("rotation.started payload = %v", payload)
				}
				eventPayload = payload
				sawEvent = true
			case "heartbeat":
				ts, ok := payload["timestamp"].(string)
				if !ok || ts == "" {
					t.Fatalf("heartbeat timestamp = %v", payload["timestamp"])
				}
				if _, err := time.Parse(time.RFC3339, ts); err != nil {
					t.Fatalf("heartbeat timestamp %q is not RFC3339: %v", ts, err)
				}
				heartbeatStamp = ts
				sawHeartbeat = true
			}
			currentName = ""
			currentData = ""
			if sawEvent && sawHeartbeat {
				break
			}
		}
		if sawEvent && sawHeartbeat {
			break
		}
	}
	if err := scanner.Err(); err != nil && !sawEvent && !sawHeartbeat {
		t.Fatalf("read SSE stream error = %v", err)
	}
	if !sawEvent || eventPayload == nil {
		t.Fatal("did not receive rotation.started event")
	}
	if !sawHeartbeat || heartbeatStamp != "2025-01-01T12:00:00Z" {
		t.Fatalf("heartbeat = %q (seen=%v), want 2025-01-01T12:00:00Z", heartbeatStamp, sawHeartbeat)
	}

	_ = resp.Body.Close()
	cancel()
	waitForClients(t, hub, 0, time.Second)
}

type flushRecorder struct {
	header  http.Header
	body    strings.Builder
	status  int
	flushed int
}

func (r *flushRecorder) Header() http.Header {
	return r.header
}

func (r *flushRecorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	return r.body.Write(data)
}

func (r *flushRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

func (r *flushRecorder) Flush() {
	r.flushed++
}

func TestHandlerDisconnectUnsubscribes(t *testing.T) {
	bus := observability.NewEventBus()
	hub, err := NewHub(bus, Options{HeartbeatInterval: time.Hour})
	if err != nil {
		t.Fatalf("NewHub() error = %v", err)
	}
	defer hub.Close()
	handler := NewHandler(hub, HandlerOptions{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil).WithContext(ctx)
	rec := &flushRecorder{header: make(http.Header)}
	handler.ServeHTTP(rec, req)
	if rec.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.status)
	}
	if rec.flushed == 0 {
		t.Fatal("handler did not flush SSE response")
	}
	if got := hub.clientCount(); got != 0 {
		t.Fatalf("clientCount() after disconnect = %d, want 0", got)
	}
}

func TestHandlerWithoutFlusherReturns500(t *testing.T) {
	bus := observability.NewEventBus()
	hub, err := NewHub(bus, Options{HeartbeatInterval: time.Hour})
	if err != nil {
		t.Fatalf("NewHub() error = %v", err)
	}
	defer hub.Close()
	handler := NewHandler(hub, HandlerOptions{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil)
	rec := &noFlushRecorder{header: make(http.Header)}
	handler.ServeHTTP(rec, req)
	if rec.status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.status)
	}
}

type noFlushRecorder struct {
	header http.Header
	status int
}

func (r *noFlushRecorder) Header() http.Header { return r.header }
func (r *noFlushRecorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	return len(data), nil
}
func (r *noFlushRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

func waitForClients(t *testing.T, hub *Hub, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if got := hub.clientCount(); got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("clientCount() = %d, want %d", hub.clientCount(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
