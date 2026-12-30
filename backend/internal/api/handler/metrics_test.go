package handler_test

import (
	"net/http"
	"strings"
	"testing"

	"rotator/backend/internal/domain"
)

func TestMetricsAndHealthContract(t *testing.T) {
	env := newTestEnv(t, testEnvOptions{})
	env.metrics.IncRotations(domain.TriggerManual)

	rec, req := env.do(t, http.MethodGet, "/metrics", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain") {
		t.Fatalf("metrics Content-Type = %q, want text/plain", got)
	}
	if body := rec.Body.String(); !strings.Contains(body, `rotator_rotations_total{trigger="manual"} 1`) {
		t.Fatalf("metrics body missing counter: %s", body)
	}

	rec, req = env.do(t, http.MethodGet, "/health", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain") {
		t.Fatalf("health Content-Type = %q, want text/plain", got)
	}
	if body := rec.Body.String(); body != "ok" {
		t.Fatalf("health body = %q, want ok", body)
	}
}
