package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rotator/backend/internal/api/jsonapi"
)

func TestRecoveryReturnsJSONAPIError(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler := Recovery(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != jsonapi.MediaType {
		t.Fatalf("Content-Type = %q, want %q", got, jsonapi.MediaType)
	}
	if strings.Contains(rec.Body.String(), "boom") {
		t.Fatalf("response leaked panic value: %s", rec.Body.String())
	}
	var body struct {
		Errors []struct {
			Status string `json:"status"`
			Code   string `json:"code"`
			Title  string `json:"title"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if len(body.Errors) != 1 || body.Errors[0].Status != "500" ||
		body.Errors[0].Code != "internal_error" || body.Errors[0].Title == "" {
		t.Fatalf("errors = %+v, want 500 internal_error", body.Errors)
	}

	var entry map[string]any
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatalf("decode log entry: %v", err)
	}
	if entry["msg"] != "panic recovered" || entry["panic"] != "boom" ||
		entry["method"] != "GET" || entry["path"] != "/panic" {
		t.Fatalf("log entry = %v", entry)
	}
	if stack, ok := entry["stack"].(string); !ok || stack == "" {
		t.Fatalf("log stack = %v, want non-empty", entry["stack"])
	}
}

func TestRecoveryPassesThroughWithoutPanic(t *testing.T) {
	handler := Recovery(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ok", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
}
