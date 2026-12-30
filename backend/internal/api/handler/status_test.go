package handler_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"rotator/backend/internal/api/jsonapi"
)

func TestStatusContract_R18(t *testing.T) {
	env := newTestEnv(t, testEnvOptions{})
	rec, req := env.request(t, http.MethodGet, "/api/v1/status", "", map[string]string{
		"Origin": "http://localhost:5173",
	})
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != jsonapi.MediaType {
		t.Fatalf("Content-Type = %q, want %q", got, jsonapi.MediaType)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want allowed origin", got)
	}

	var body struct {
		Data struct {
			ID         string         `json:"id"`
			Type       string         `json:"type"`
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if body.Data.ID != "current" || body.Data.Type != "status" {
		t.Fatalf("resource = %s/%s, want current/status", body.Data.ID, body.Data.Type)
	}
	activeIP, exists := body.Data.Attributes["active-ip"]
	if !exists || activeIP != nil {
		t.Fatalf("active-ip = %#v (present=%v), want null (R18)", activeIP, exists)
	}
	if body.Data.Attributes["egress-source"] != "manual" {
		t.Fatalf("egress-source = %v, want manual", body.Data.Attributes["egress-source"])
	}
	if body.Data.Attributes["uptime-seconds"] != float64(5) {
		t.Fatalf("uptime-seconds = %v, want 5", body.Data.Attributes["uptime-seconds"])
	}
	if body.Data.Attributes["searching"] != false {
		t.Fatalf("searching = %v, want false", body.Data.Attributes["searching"])
	}
	if _, exists := body.Data.Attributes["current-rotation-id"]; !exists {
		t.Fatal("current-rotation-id missing; want null field present")
	}
}

func TestCORSPreflightForEventsEndpoint(t *testing.T) {
	env := newTestEnv(t, testEnvOptions{})
	rec, _ := env.request(t, http.MethodOptions, "/api/v1/events", "", map[string]string{
		"Origin":                        "http://localhost:5173",
		"Access-Control-Request-Method": http.MethodGet,
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want allowed origin", got)
	}
}
