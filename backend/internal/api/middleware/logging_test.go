package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoggingRecordsRequestAndPreservesFlusher(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler := Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("wrapped ResponseWriter does not implement http.Flusher")
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("created"))
		flusher.Flush()
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))
	if rec.Code != http.StatusCreated || rec.Body.String() != "created" {
		t.Fatalf("response = %d %q, want 201 created", rec.Code, rec.Body.String())
	}
	if !rec.Flushed {
		t.Fatal("underlying flusher was not called")
	}

	var entry map[string]any
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatalf("decode log entry: %v", err)
	}
	if entry["msg"] != "http request" || entry["method"] != "GET" || entry["path"] != "/api/v1/status" {
		t.Fatalf("log entry = %v", entry)
	}
	if entry["status"] != float64(http.StatusCreated) || entry["bytes"] != float64(7) {
		t.Fatalf("log status/bytes = %v/%v", entry["status"], entry["bytes"])
	}
	if _, ok := entry["duration_ms"].(float64); !ok {
		t.Fatalf("log duration_ms = %v, want number", entry["duration_ms"])
	}
}

func TestLoggingRoutesV1ToGatewayLogger(t *testing.T) {
	var apiLogs, gatewayLogs bytes.Buffer
	apiLogger := slog.New(slog.NewTextHandler(&apiLogs, nil))
	gatewayLogger := slog.New(slog.NewTextHandler(&gatewayLogs, nil))
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := LoggingRoutes(apiLogger, gatewayLogger)(ok)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil))
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))

	gatewayText := gatewayLogs.String()
	apiText := apiLogs.String()
	if !strings.Contains(gatewayText, "path=/v1/chat/completions") {
		t.Fatalf("gateway log missing /v1 access log: %q", gatewayText)
	}
	if strings.Contains(apiText, "/v1/chat/completions") {
		t.Fatalf("api log contains /v1 access log: %q", apiText)
	}
	if !strings.Contains(apiText, "path=/api/v1/status") {
		t.Fatalf("api log missing management access log: %q", apiText)
	}
	if strings.Contains(gatewayText, "/api/v1/status") {
		t.Fatalf("gateway log contains management access log: %q", gatewayText)
	}
}

func TestLoggingDefaultsToOKStatus(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler := Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var entry map[string]any
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatalf("decode log entry: %v", err)
	}
	if entry["status"] != float64(http.StatusOK) || entry["bytes"] != float64(2) {
		t.Fatalf("log status/bytes = %v/%v", entry["status"], entry["bytes"])
	}
}
