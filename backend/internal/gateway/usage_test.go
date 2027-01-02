package gateway

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	_ "modernc.org/sqlite"

	"rotator/backend/internal/observability/metrics"
)

func TestParseUsageOpenAI(t *testing.T) {
	usage, ok := parseUsageOpenAI([]byte(`{"id":"x","model":"m","usage":{"prompt_tokens":11,"completion_tokens":22,"total_tokens":33}}`))
	if !ok {
		t.Fatal("parseUsageOpenAI() ok = false, want true")
	}
	if usage.PromptTokens != 11 || usage.CompletionTokens != 22 || usage.TotalTokens != 33 {
		t.Fatalf("usage = %+v, want 11/22/33", usage)
	}
	if _, ok := parseUsageOpenAI([]byte(`{"id":"x"}`)); ok {
		t.Fatal("parseUsageOpenAI() ok = true for missing usage, want false")
	}
	if _, ok := parseUsageOpenAI([]byte(`not-json`)); ok {
		t.Fatal("parseUsageOpenAI() ok = true for invalid JSON, want false")
	}
	fallback, ok := parseUsageOpenAI([]byte(`{"usage":{"input_tokens":5,"output_tokens":6}}`))
	if !ok || fallback.PromptTokens != 5 || fallback.CompletionTokens != 6 || fallback.TotalTokens != 11 {
		t.Fatalf("input/output usage = %+v ok=%t, want 5/6/11", fallback, ok)
	}
}

func TestParseUsageStream(t *testing.T) {
	chunks := [][]byte{
		[]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"),
		[]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":"),
		[]byte("7,\"completion_tokens\":9,\"total_tokens\":16}}\r\n\r\n"),
		[]byte("data: [DONE]\n\n"),
	}
	usage, ok := parseUsageStream(chunks...)
	if !ok {
		t.Fatal("parseUsageStream() ok = false, want true")
	}
	if usage.PromptTokens != 7 || usage.CompletionTokens != 9 || usage.TotalTokens != 16 {
		t.Fatalf("usage = %+v, want 7/9/16", usage)
	}
	if _, ok := parseUsageStream([]byte("data: {\"choices\":[]}\n\ndata: [DONE]\n\n")); ok {
		t.Fatal("parseUsageStream() ok = true without usage, want false")
	}
	// Final usage line without trailing newline is still observed.
	tail, ok := parseUsageStream([]byte(`data: {"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`))
	if !ok || tail.TotalTokens != 3 {
		t.Fatalf("tail usage = %+v ok=%t, want total 3", tail, ok)
	}
}

func openUsageTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	schema, err := os.ReadFile(filepath.Join("..", "..", "migrations", "0004_token_usage.sql"))
	if err != nil {
		t.Fatalf("read migration error = %v", err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatalf("apply migration error = %v", err)
	}
	return db
}

func usageGateway(t *testing.T, upstream *httptest.Server, store UsageStore, collector *metrics.Metrics, engineEngine Engine) *Gateway {
	t.Helper()
	if engineEngine == nil {
		engineEngine = newScriptedEngine(leaseForServer(t, "203.0.113.1", upstream))
	}
	gw, err := New(engineEngine, Options{
		Upstream: UpstreamOptions{
			BaseURL:      upstream.URL + "/v1",
			AnthropicURL: upstream.URL + "/v1/messages",
		},
		EgressMode:          "proxy",
		UsageStore:          store,
		MaxRetries:          3,
		ProbeThresholdBytes: 1 << 20,
		Metrics:             collector,
		Logger:              quietLogger(),
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return gw
}

func usageRowCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM token_usage`).Scan(&count); err != nil {
		t.Fatalf("count token_usage error = %v", err)
	}
	return count
}

func TestUsagePersisted(t *testing.T) {
	t.Run("non-stream", func(t *testing.T) {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"x","model":"test-model","usage":{"prompt_tokens":3,"completion_tokens":4,"total_tokens":7}}`)
		}))
		defer upstream.Close()
		db := openUsageTestDB(t)
		store := NewSQLUsageStore(db)
		gw := usageGateway(t, upstream, store, nil, nil)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"test-model","messages":[]}`))
		gw.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		var (
			ip, model, endpoint string
			prompt, completion  int
			total               int
			duration, createdAt int64
		)
		err := db.QueryRow(`SELECT ip, model, endpoint, prompt_tokens, completion_tokens, total_tokens, duration_ms, created_at FROM token_usage`).
			Scan(&ip, &model, &endpoint, &prompt, &completion, &total, &duration, &createdAt)
		if err != nil {
			t.Fatalf("query token_usage error = %v", err)
		}
		if ip != "203.0.113.1" || model != "test-model" || endpoint != "/v1/chat/completions" ||
			prompt != 3 || completion != 4 || total != 7 || duration < 0 || createdAt <= 0 {
			t.Fatalf("row = ip:%q model:%q endpoint:%q tokens:%d/%d/%d duration:%d created:%d",
				ip, model, endpoint, prompt, completion, total, duration, createdAt)
		}
		today, err := store.Today(context.Background(), createdAt-1)
		if err != nil {
			t.Fatalf("Today() error = %v", err)
		}
		if today.PromptTokens != 3 || today.CompletionTokens != 4 || today.TotalTokens != 7 || today.Requests != 1 {
			t.Fatalf("Today() = %+v", today)
		}
	})

	t.Run("retry persists only served response once", func(t *testing.T) {
		var calls int32
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			if atomic.AddInt32(&calls, 1) == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = io.WriteString(w, `{"error":"quota"}`)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"x","model":"retry-model","usage":{"prompt_tokens":10,"completion_tokens":20,"total_tokens":30}}`)
		}))
		defer upstream.Close()
		db := openUsageTestDB(t)
		store := NewSQLUsageStore(db)
		engine := newScriptedEngine(
			leaseForServer(t, "203.0.113.1", upstream),
			leaseForServer(t, "203.0.113.2", upstream),
		)
		gw := usageGateway(t, upstream, store, nil, engine)

		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"retry-model"}`)))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if got := atomic.LoadInt32(&calls); got != 2 {
			t.Fatalf("upstream calls = %d, want 2", got)
		}
		if count := usageRowCount(t, db); count != 1 {
			t.Fatalf("token_usage rows = %d, want 1 (only served response)", count)
		}
		var total int
		if err := db.QueryRow(`SELECT total_tokens FROM token_usage`).Scan(&total); err != nil {
			t.Fatalf("query total_tokens error = %v", err)
		}
		if total != 30 {
			t.Fatalf("persisted total_tokens = %d, want 30", total)
		}
	})

	t.Run("stream preserves bytes and persists", func(t *testing.T) {
		upstreamBody := "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n" +
			"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":6,\"total_tokens\":11}}\n\n" +
			"data: [DONE]\n\n"
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, upstreamBody)
		}))
		defer upstream.Close()
		db := openUsageTestDB(t)
		store := NewSQLUsageStore(db)
		gw := usageGateway(t, upstream, store, nil, nil)

		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"stream-model","stream":true}`)))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if rec.Body.String() != upstreamBody {
			t.Fatalf("stream body altered:\ngot:  %q\nwant: %q", rec.Body.String(), upstreamBody)
		}
		var model string
		var total int
		err := db.QueryRow(`SELECT model, total_tokens FROM token_usage`).Scan(&model, &total)
		if err != nil {
			t.Fatalf("query token_usage error = %v", err)
		}
		if model != "stream-model" || total != 11 {
			t.Fatalf("stream row model=%q total=%d, want stream-model/11", model, total)
		}
	})

	t.Run("missing usage debug only and no row", func(t *testing.T) {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"x","model":"no-usage"}`)
		}))
		defer upstream.Close()
		db := openUsageTestDB(t)
		store := NewSQLUsageStore(db)
		var logs bytes.Buffer
		gw, err := New(newScriptedEngine(leaseForServer(t, "203.0.113.1", upstream)), Options{
			Upstream:            UpstreamOptions{BaseURL: upstream.URL + "/v1"},
			EgressMode:          "proxy",
			UsageStore:          store,
			ProbeThresholdBytes: 1 << 20,
			Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{
				Level: slog.LevelDebug,
			})),
		})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"no-usage"}`)))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if count := usageRowCount(t, db); count != 0 {
			t.Fatalf("token_usage rows = %d, want 0", count)
		}
		text := logs.String()
		if !strings.Contains(text, "level=DEBUG") || strings.Contains(text, "level=WARN") || strings.Contains(text, "level=ERROR") {
			t.Fatalf("missing usage logs = %q, want DEBUG only", text)
		}
	})
}

func TestUsageStreamNestedFamilies_A7(t *testing.T) {
	cases := []struct {
		name       string
		path       string
		body       string
		model      string
		stream     string
		wantPrompt int
		wantComp   int
		wantTotal  int
	}{
		{
			name:  "messages nested message.usage and delta usage",
			path:  "/v1/messages",
			body:  `{"model":"claude-stream","messages":[{"role":"user","content":"hi"}],"stream":true}`,
			model: "claude-stream",
			stream: "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"usage\":{\"input_tokens\":12,\"output_tokens\":1}}}\n\n" +
				"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"hi\"}}\n\n" +
				"data: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":9}}\n\n" +
				"data: {\"type\":\"message_stop\"}\n\n",
			wantPrompt: 12,
			wantComp:   9,
			wantTotal:  21,
		},
		{
			name:  "responses nested response.usage",
			path:  "/v1/responses",
			body:  `{"model":"resp-stream","input":"hi","stream":true}`,
			model: "resp-stream",
			stream: "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hi\"}\n\n" +
				"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_1\",\"usage\":{\"input_tokens\":8,\"output_tokens\":5,\"total_tokens\":13}}}\n\n",
			wantPrompt: 8,
			wantComp:   5,
			wantTotal:  13,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(http.StatusOK)
				_, _ = io.WriteString(w, tc.stream)
			}))
			defer upstream.Close()
			db := openUsageTestDB(t)
			store := NewSQLUsageStore(db)
			gw := usageGateway(t, upstream, store, nil, nil)

			rec := httptest.NewRecorder()
			gw.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
			if rec.Body.String() != tc.stream {
				t.Fatalf("stream body altered:\ngot:  %q\nwant: %q", rec.Body.String(), tc.stream)
			}
			var (
				model, endpoint           string
				prompt, completion, total int
			)
			err := db.QueryRow(`SELECT model, endpoint, prompt_tokens, completion_tokens, total_tokens FROM token_usage`).
				Scan(&model, &endpoint, &prompt, &completion, &total)
			if err != nil {
				t.Fatalf("query token_usage error = %v", err)
			}
			if model != tc.model || endpoint != tc.path || prompt != tc.wantPrompt || completion != tc.wantComp || total != tc.wantTotal {
				t.Fatalf("row = model:%q endpoint:%q tokens:%d/%d/%d, want %q %q %d/%d/%d",
					model, endpoint, prompt, completion, total, tc.model, tc.path, tc.wantPrompt, tc.wantComp, tc.wantTotal)
			}
		})
	}
}

func TestStreamUsageObserverOversizedLineBounded_A7(t *testing.T) {
	var observer streamUsageObserver
	huge := bytes.Repeat([]byte("x"), 2<<20)
	if _, err := observer.Write(huge); err != nil {
		t.Fatalf("observer.Write() error = %v", err)
	}
	if got := len(observer.pending); got > 1<<20 {
		t.Fatalf("pending bytes after oversized line = %d, want <= 1MiB cap", got)
	}
	if _, err := observer.Write([]byte("\ndata: {\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":5,\"total_tokens\":9}}\n\n")); err != nil {
		t.Fatalf("observer.Write() after oversized line error = %v", err)
	}
	usage, ok := observer.Usage()
	if !ok || usage.PromptTokens != 4 || usage.CompletionTokens != 5 || usage.TotalTokens != 9 {
		t.Fatalf("usage after oversized line = %+v ok=%t, want 4/5/9", usage, ok)
	}
}

func TestUsageStreamOversizedLinePassesThrough_A7(t *testing.T) {
	hugeLine := "data: " + strings.Repeat("x", 2<<20)
	upstreamBody := hugeLine + "\n\ndata: {\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":5,\"total_tokens\":9}}\n\ndata: [DONE]\n\n"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, upstreamBody)
	}))
	defer upstream.Close()
	db := openUsageTestDB(t)
	store := NewSQLUsageStore(db)
	gw := usageGateway(t, upstream, store, nil, nil)

	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"oversized","stream":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != upstreamBody {
		t.Fatalf("stream body altered: got len %d want len %d", len(rec.Body.String()), len(upstreamBody))
	}
	var total int
	if err := db.QueryRow(`SELECT total_tokens FROM token_usage`).Scan(&total); err != nil {
		t.Fatalf("query token_usage error = %v", err)
	}
	if total != 9 {
		t.Fatalf("persisted total_tokens = %d, want 9", total)
	}
}

func TestUsageMetrics_A7(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"x","model":"test-model","usage":{"prompt_tokens":3,"completion_tokens":4,"total_tokens":7}}`)
	}))
	defer upstream.Close()
	collector := metrics.New()
	gw := usageGateway(t, upstream, nil, collector, nil)
	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"test-model"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	collector.RecordGatewayTokens("big-model", 250, 250, 800)
	out := collector.String()
	for _, want := range []string{
		`# TYPE gateway_tokens_total counter`,
		`gateway_tokens_total{direction="prompt"} 253`,
		`gateway_tokens_total{direction="completion"} 254`,
		`gateway_tokens_total{direction="total"} 807`,
		`# TYPE gateway_requests_tokens_histogram histogram`,
		`gateway_requests_tokens_histogram_bucket{model="test-model",le="100"} 1`,
		`gateway_requests_tokens_histogram_bucket{model="test-model",le="500"} 1`,
		`gateway_requests_tokens_histogram_bucket{model="test-model",le="+Inf"} 1`,
		`gateway_requests_tokens_histogram_sum{model="test-model"} 7`,
		`gateway_requests_tokens_histogram_count{model="test-model"} 1`,
		`gateway_requests_tokens_histogram_bucket{model="big-model",le="500"} 0`,
		`gateway_requests_tokens_histogram_bucket{model="big-model",le="1000"} 1`,
		`gateway_requests_tokens_histogram_sum{model="big-model"} 800`,
		`gateway_requests_tokens_histogram_count{model="big-model"} 1`,
	} {
		if !strings.Contains(out, want+"\n") {
			t.Fatalf("metrics output missing %q\n%s", want, out)
		}
	}
}
