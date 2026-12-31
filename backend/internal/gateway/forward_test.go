package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/rotation"
)

func TestForwardStatusClassification_R5(t *testing.T) {
	body := `{"error":"upstream"}`
	cases := []struct {
		name        string
		status      int
		wantStatus  int
		wantBurns   int
		wantReason  domain.BurnReason
		passthrough bool
	}{
		{
			name:       "2xx response passed through",
			status:     http.StatusOK,
			wantStatus: http.StatusOK,
			wantBurns:  0,
		},
		{
			name:       "429 quota retried and burned",
			status:     http.StatusTooManyRequests,
			wantStatus: http.StatusOK,
			wantBurns:  1,
			wantReason: domain.BurnReasonQuotaExceeded,
		},
		{
			name:        "5xx response passed through",
			status:      http.StatusBadGateway,
			wantStatus:  http.StatusBadGateway,
			wantBurns:   0,
			passthrough: true,
		},
		{
			name:        "non-429 4xx response passed through",
			status:      http.StatusBadRequest,
			wantStatus:  http.StatusBadRequest,
			wantBurns:   0,
			passthrough: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first, firstRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Request-Id", "req-123")
				w.Header().Set("X-Secret", "drop-me")
				w.Header().Set("X-Custom", "drop-me-too")
				if tc.passthrough {
					w.Header().Set("Retry-After", "9")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(body))
			})
			leases := []rotation.Lease{leaseForServer(t, "203.0.113.1", first)}

			var secondRec *upstreamRecorder
			if tc.status == http.StatusTooManyRequests {
				second, rec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(`{"ok":true}`))
				})
				secondRec = rec
				leases = append(leases, leaseForServer(t, "203.0.113.2", second))
			}

			engine := newScriptedEngine(leases...)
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

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			burns := engine.burnsSnapshot()
			if len(burns) != tc.wantBurns {
				t.Fatalf("burns = %+v, want %d", burns, tc.wantBurns)
			}
			if tc.wantBurns > 0 {
				if burns[0].ip != "203.0.113.1" || burns[0].reason != tc.wantReason {
					t.Fatalf("burn = %+v, want IP 203.0.113.1 reason %q", burns[0], tc.wantReason)
				}
			}
			if got := len(firstRec.requests()); got != 1 {
				t.Fatalf("first backend requests = %d, want 1", got)
			}

			switch {
			case tc.passthrough:
				if rec.Body.String() != body {
					t.Fatalf("body = %q, want %q", rec.Body.String(), body)
				}
				if rec.Header().Get("X-Request-Id") != "req-123" {
					t.Fatalf("X-Request-Id = %q, want req-123", rec.Header().Get("X-Request-Id"))
				}
				if rec.Header().Get("Retry-After") != "9" {
					t.Fatalf("Retry-After = %q, want 9", rec.Header().Get("Retry-After"))
				}
				if rec.Header().Get("X-Secret") != "" || rec.Header().Get("X-Custom") != "" {
					t.Fatalf("unsafe headers forwarded: %+v", rec.Header())
				}
			case tc.status == http.StatusTooManyRequests:
				if got := len(secondRec.requests()); got != 1 {
					t.Fatalf("second backend requests = %d, want 1", got)
				}
				if rec.Body.String() != `{"ok":true}` {
					t.Fatalf("body = %q, want retry response", rec.Body.String())
				}
			default:
				if rec.Body.String() != body {
					t.Fatalf("body = %q, want %q", rec.Body.String(), body)
				}
				if rec.Header().Get("X-Request-Id") != "req-123" {
					t.Fatalf("X-Request-Id = %q, want req-123", rec.Header().Get("X-Request-Id"))
				}
				if rec.Header().Get("X-Custom") != "drop-me-too" {
					t.Fatalf("X-Custom = %q, want preserved on 2xx", rec.Header().Get("X-Custom"))
				}
			}
		})
	}
}
