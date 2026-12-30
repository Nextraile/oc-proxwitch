package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"rotator/backend/internal/api/jsonapi"
)

func TestOpenAPIValidatorAcceptsValidRequest(t *testing.T) {
	validator, err := OpenAPIValidator()
	if err != nil {
		t.Fatalf("OpenAPIValidator() error = %v", err)
	}
	called := false
	handler := validator(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if !called {
		t.Fatal("validator rejected a valid request")
	}
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("response = %d %q, want 200 ok", rec.Code, rec.Body.String())
	}
}

func TestOpenAPIValidatorRejectsInvalidQuery(t *testing.T) {
	validator, err := OpenAPIValidator()
	if err != nil {
		t.Fatalf("OpenAPIValidator() error = %v", err)
	}
	called := false
	handler := validator(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rotations?page[size]=500", nil)
	handler.ServeHTTP(rec, req)
	if called {
		t.Fatal("validator accepted an invalid query")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != jsonapi.MediaType {
		t.Fatalf("Content-Type = %q, want %q", got, jsonapi.MediaType)
	}
	var body struct {
		Errors []struct {
			Status string `json:"status"`
			Code   string `json:"code"`
			Title  string `json:"title"`
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if len(body.Errors) != 1 {
		t.Fatalf("errors = %+v, want one error", body.Errors)
	}
	if body.Errors[0].Status != "400" || body.Errors[0].Code != "invalid_request" || body.Errors[0].Title == "" || body.Errors[0].Detail == "" {
		t.Fatalf("error object = %+v", body.Errors[0])
	}
}

func TestOpenAPIValidatorRejectsUnknownPath(t *testing.T) {
	validator, err := OpenAPIValidator()
	if err != nil {
		t.Fatalf("OpenAPIValidator() error = %v", err)
	}
	handler := validator(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/not-in-spec", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != jsonapi.MediaType {
		t.Fatalf("Content-Type = %q, want %q", got, jsonapi.MediaType)
	}
	var body struct {
		Errors []map[string]any `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if len(body.Errors) != 1 || body.Errors[0]["status"] != "404" {
		t.Fatalf("errors = %+v, want 404 error", body.Errors)
	}
}
