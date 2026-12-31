package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rotator/backend/internal/domain"
)

func assertProbeRequest(t *testing.T, req recordedRequest, wantPath, wantModel, wantField string) {
	t.Helper()
	if req.Method != http.MethodPost || req.Path != wantPath {
		t.Fatalf("probe request = %s %s, want POST %s", req.Method, req.Path, wantPath)
	}
	payload := mustDecodeJSON(t, req.Body)
	if payload["model"] != wantModel {
		t.Fatalf("probe model = %v, want %q", payload["model"], wantModel)
	}
	if payload["max_tokens"] != float64(1) {
		t.Fatalf("probe max_tokens = %v, want 1", payload["max_tokens"])
	}
	if payload["stream"] != false {
		t.Fatalf("probe stream = %v, want false", payload["stream"])
	}
	if wantField != "" {
		if _, ok := payload[wantField]; !ok {
			t.Fatalf("probe payload missing %q: %v", wantField, payload)
		}
	}
}

func TestProbeFirstForLargeBody_R20(t *testing.T) {
	const original = `{"model":"big-pickle","messages":[{"role":"user","content":"hello"}],"stream":false}`
	srv, rec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, call int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if call == 1 {
			_, _ = w.Write([]byte(`{"probe":"ok"}`))
			return
		}
		_, _ = w.Write([]byte(`{"body":"ok"}`))
	})
	engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", srv))
	gw, err := New(engine, Options{
		Upstream:            testUpstreamOptions(),
		ProbeThresholdBytes: 16,
		MaxRetryBodyBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(original))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK || res.Body.String() != `{"body":"ok"}` {
		t.Fatalf("response = %d %q, want 200 body response", res.Code, res.Body.String())
	}
	reqs := rec.requests()
	if len(reqs) != 2 {
		t.Fatalf("upstream requests = %d, want probe then one body", len(reqs))
	}
	assertProbeRequest(t, reqs[0], "/chat/completions", "big-pickle", "messages")
	if reqs[1].Body != original {
		t.Fatalf("body request = %q, want original body", reqs[1].Body)
	}
	if burns := engine.burnsSnapshot(); len(burns) != 0 {
		t.Fatalf("burns = %+v, want none", burns)
	}
	if waits := engine.waitCount(); waits != 1 {
		t.Fatalf("WaitForLease calls = %d, want 1", waits)
	}
}

func TestProbe429BurnsAndProbesNextCandidate_R20(t *testing.T) {
	const original = `{"model":"big-pickle","messages":[{"role":"user","content":"hello"}],"stream":false}`
	first, firstRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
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
		_, _ = w.Write([]byte(`{"body":"ok"}`))
	})
	engine := newScriptedEngine(
		leaseForServer(t, "203.0.113.1", first),
		leaseForServer(t, "203.0.113.2", second),
	)
	gw, err := New(engine, Options{
		Upstream:            testUpstreamOptions(),
		MaxRetries:          3,
		ProbeThresholdBytes: 16,
		MaxRetryBodyBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(original))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK || res.Body.String() != `{"body":"ok"}` {
		t.Fatalf("response = %d %q, want 200 body response", res.Code, res.Body.String())
	}
	firstReqs := firstRec.requests()
	if len(firstReqs) != 1 {
		t.Fatalf("first candidate requests = %d, want probe only (one probe per candidate)", len(firstReqs))
	}
	assertProbeRequest(t, firstReqs[0], "/chat/completions", "big-pickle", "messages")
	secondReqs := secondRec.requests()
	if len(secondReqs) != 2 {
		t.Fatalf("second candidate requests = %d, want probe then body", len(secondReqs))
	}
	assertProbeRequest(t, secondReqs[0], "/chat/completions", "big-pickle", "messages")
	if secondReqs[1].Body != original {
		t.Fatalf("second candidate body = %q, want original body", secondReqs[1].Body)
	}
	burns := engine.burnsSnapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonQuotaExceeded {
		t.Fatalf("burns = %+v, want one quota_exceeded burn for 203.0.113.1", burns)
	}
	if waits := engine.waitCount(); waits != 2 {
		t.Fatalf("WaitForLease calls = %d, want 2", waits)
	}
}

func TestProbe5xxReturns503WithoutBurn_R20(t *testing.T) {
	srv, rec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"outage"}`))
	})
	engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", srv))
	gw, err := New(engine, Options{
		Upstream:            testUpstreamOptions(),
		MaxRetries:          3,
		ProbeThresholdBytes: 16,
		MaxRetryBodyBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
		strings.NewReader(`{"model":"big-pickle","messages":[{"role":"user","content":"hello"}]}`))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503, body=%s", res.Code, res.Body.String())
	}
	if got := len(rec.requests()); got != 1 {
		t.Fatalf("upstream requests = %d, want probe only", got)
	}
	if burns := engine.burnsSnapshot(); len(burns) != 0 {
		t.Fatalf("burns = %+v, want none on probe 5xx", burns)
	}
	if waits := engine.waitCount(); waits != 1 {
		t.Fatalf("WaitForLease calls = %d, want 1", waits)
	}
}

func TestProbeMatchesFamilyAndModel_R20(t *testing.T) {
	cases := []struct {
		name       string
		path       string
		wantPath   string
		body       string
		probeField string
	}{
		{
			name:       "openai chat",
			path:       "/v1/chat/completions",
			wantPath:   "/chat/completions",
			body:       `{"model":"special-model","messages":[{"role":"user","content":"hello"}]}`,
			probeField: "messages",
		},
		{
			name:       "openai responses",
			path:       "/v1/responses",
			wantPath:   "/responses",
			body:       `{"model":"special-model","input":"hello"}`,
			probeField: "input",
		},
		{
			name:       "anthropic messages",
			path:       "/v1/messages",
			wantPath:   "/anthropic/v1/messages",
			body:       `{"model":"special-model","messages":[{"role":"user","content":"hello"}]}`,
			probeField: "messages",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, rec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"ok":true}`))
			})
			engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", srv))
			gw, err := New(engine, Options{
				Upstream:            testUpstreamOptions(),
				ProbeThresholdBytes: 16,
				MaxRetryBodyBytes:   1 << 20,
			})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			res := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			gw.ServeHTTP(res, req)

			if res.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200, body=%s", res.Code, res.Body.String())
			}
			reqs := rec.requests()
			if len(reqs) != 2 {
				t.Fatalf("upstream requests = %d, want probe then body", len(reqs))
			}
			assertProbeRequest(t, reqs[0], tc.wantPath, "special-model", tc.probeField)
			if reqs[1].Path != tc.wantPath || reqs[1].Body != tc.body {
				t.Fatalf("body request = %s %q, want %s original body", reqs[1].Path, reqs[1].Body, tc.wantPath)
			}
		})
	}
}

func TestProbeUsesConfiguredDefaultModel_R20(t *testing.T) {
	const original = `{"messages":[{"role":"user","content":"hello configured model"}]}`
	srv, rec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, call int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if call == 1 {
			_, _ = w.Write([]byte(`{"probe":"ok"}`))
			return
		}
		_, _ = w.Write([]byte(`{"body":"ok"}`))
	})
	engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", srv))
	upstream := testUpstreamOptions()
	upstream.DefaultModel = "configured-model"
	gw, err := New(engine, Options{
		Upstream:            upstream,
		ProbeThresholdBytes: 16,
		MaxRetryBodyBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(original))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK || res.Body.String() != `{"body":"ok"}` {
		t.Fatalf("response = %d %q, want 200 body response", res.Code, res.Body.String())
	}
	reqs := rec.requests()
	if len(reqs) != 2 {
		t.Fatalf("upstream requests = %d, want probe then body", len(reqs))
	}
	assertProbeRequest(t, reqs[0], "/chat/completions", "configured-model", "messages")
	if reqs[1].Body != original {
		t.Fatalf("body request = %q, want original body without model rewrite", reqs[1].Body)
	}
	if burns := engine.burnsSnapshot(); len(burns) != 0 {
		t.Fatalf("burns = %+v, want none", burns)
	}
}

func TestProbeSkippedForUnknownFamily_R20(t *testing.T) {
	const original = `{"model":"big-pickle","input":"hello padding padding"}`
	srv, rec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", srv))
	gw, err := New(engine, Options{
		Upstream:            testUpstreamOptions(),
		ProbeThresholdBytes: 16,
		MaxRetryBodyBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/embeddings", strings.NewReader(original))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", res.Code, res.Body.String())
	}
	reqs := rec.requests()
	if len(reqs) != 1 {
		t.Fatalf("upstream requests = %d, want only the original request (probe skipped)", len(reqs))
	}
	if reqs[0].Path != "/embeddings" || reqs[0].Body != original {
		t.Fatalf("request = %s %q, want /embeddings original body", reqs[0].Path, reqs[0].Body)
	}
	if burns := engine.burnsSnapshot(); len(burns) != 0 {
		t.Fatalf("burns = %+v, want none", burns)
	}
}
