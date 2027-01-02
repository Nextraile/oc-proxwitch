package gateway

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"rotator/backend/internal/rotation"
)

type memCatalogStore struct {
	mu        sync.Mutex
	models    []CatalogModel
	listErr   error
	listCalls int
	syncs     [][]CatalogModel
	syncAt    []int64
	err       error
}

func (s *memCatalogStore) List(context.Context) ([]CatalogModel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listCalls++
	if s.listErr != nil {
		return nil, s.listErr
	}
	out := make([]CatalogModel, len(s.models))
	copy(out, s.models)
	return out, nil
}

func (s *memCatalogStore) Sync(_ context.Context, models []CatalogModel, discoveredAt int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	copied := make([]CatalogModel, len(models))
	copy(copied, models)
	s.syncs = append(s.syncs, copied)
	s.syncAt = append(s.syncAt, discoveredAt)
	return nil
}

func (s *memCatalogStore) syncCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.syncs)
}

func (s *memCatalogStore) listCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listCalls
}

func (s *memCatalogStore) lastSync() []CatalogModel {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.syncs) == 0 {
		return nil
	}
	return append([]CatalogModel(nil), s.syncs[len(s.syncs)-1]...)
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestModelDiscoveryWorker_Interval(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	var authHeaders []string
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		call := requests
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"object":"list","data":[{"id":"model-%d","protocol":"openai","created":100,"owned_by":"acme"}]}`, call)
	}))
	defer srv.Close()

	var closes int32
	lease := leaseForServer(t, "203.0.113.1", srv)
	lease.Close = func() error {
		atomic.AddInt32(&closes, 1)
		return nil
	}
	engine := newScriptedEngine(lease)
	store := &memCatalogStore{}
	worker, err := NewModelDiscovery(ModelDiscoveryOptions{
		URL:          "http://models.test/v1/models",
		Interval:     15 * time.Millisecond,
		EgressMode:   "proxy",
		LeaseTimeout: 100 * time.Millisecond,
		Timeout:      time.Second,
		Store:        store,
		Engine:       engine,
		Logger:       quietLogger(),
	})
	if err != nil {
		t.Fatalf("NewModelDiscovery() error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		worker.Run(ctx)
		close(done)
	}()

	deadline := time.After(2 * time.Second)
	for store.syncCount() < 2 {
		select {
		case <-deadline:
			t.Fatalf("worker syncs = %d, want at least 2 intervals", store.syncCount())
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run() did not stop after context cancellation")
	}

	if got := atomic.LoadInt32(&closes); got < 2 {
		t.Fatalf("lease closes = %d, want at least 2", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(authHeaders) < 2 {
		t.Fatalf("requests = %d, want at least 2", len(authHeaders))
	}
	for i, header := range authHeaders {
		if header != "" {
			t.Fatalf("request %d Authorization = %q, want none", i+1, header)
		}
	}
	for i, path := range paths {
		if path != "/v1/models" {
			t.Fatalf("request %d path = %q, want /v1/models", i+1, path)
		}
	}
	last := store.lastSync()
	if len(last) != 1 || last[0].Protocol != "openai" || !strings.Contains(last[0].MetadataJSON, `"owned_by":"acme"`) {
		t.Fatalf("last sync = %+v, want parsed openai model metadata", last)
	}
	if got := store.syncAt[len(store.syncAt)-1]; got <= 0 {
		t.Fatalf("sync discovered_at = %d, want > 0", got)
	}
}

func TestModelDiscoveryNoDirectFetchProxy_A1(t *testing.T) {
	var requests int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&requests, 1)
		_, _ = io.WriteString(w, `{"data":[{"id":"should-not-fetch"}]}`)
	}))
	defer srv.Close()

	engine := newScriptedEngine(rotation.Lease{IP: "203.0.113.1"})
	store := &memCatalogStore{}
	var logs bytes.Buffer
	worker, err := NewModelDiscovery(ModelDiscoveryOptions{
		URL:        srv.URL + "/v1/models",
		EgressMode: "proxy",
		Store:      store,
		Engine:     engine,
		Logger:     slog.New(slog.NewTextHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatalf("NewModelDiscovery() error = %v", err)
	}
	if err := worker.RunOnce(context.Background()); !errors.Is(err, errModelDiscoveryNoDialer) {
		t.Fatalf("RunOnce() error = %v, want errModelDiscoveryNoDialer", err)
	}
	if got := atomic.LoadInt32(&requests); got != 0 {
		t.Fatalf("direct discovery requests = %d, want 0", got)
	}
	if store.syncCount() != 0 {
		t.Fatalf("sync calls = %d, want 0", store.syncCount())
	}
	if text := logs.String(); !strings.Contains(text, "level=WARN") || !strings.Contains(text, "model discovery failed") {
		t.Fatalf("logs = %q, want warning log", text)
	}
}

func TestModelDiscoveryTunDirect_A1(t *testing.T) {
	var requests int32
	var authHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		authHeader = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, `{"data":[{"id":"direct-model","protocol":"anthropic","created":42,"owned_by":"acme"}]}`)
	}))
	defer srv.Close()

	store := &memCatalogStore{}
	worker, err := NewModelDiscovery(ModelDiscoveryOptions{
		URL:        srv.URL + "/v1/models",
		EgressMode: "tun",
		Store:      store,
		Engine:     newScriptedEngine(rotation.Lease{IP: "203.0.113.1"}),
		Logger:     quietLogger(),
	})
	if err != nil {
		t.Fatalf("NewModelDiscovery() error = %v", err)
	}
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if got := atomic.LoadInt32(&requests); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
	if authHeader != "" {
		t.Fatalf("Authorization = %q, want none", authHeader)
	}
	models := store.lastSync()
	if len(models) != 1 || models[0].ID != "direct-model" || models[0].Protocol != "anthropic" {
		t.Fatalf("synced models = %+v, want direct-model/anthropic", models)
	}
}

func TestModelDiscoveryErrorsNotCached_A1(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "http error", status: http.StatusInternalServerError, body: `{"error":"boom"}`},
		{name: "invalid json", status: http.StatusOK, body: `not-json`},
		{name: "missing id", status: http.StatusOK, body: `{"data":[{"created":1}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			store := &memCatalogStore{}
			worker, err := NewModelDiscovery(ModelDiscoveryOptions{
				URL:        "http://models.test/v1/models",
				EgressMode: "proxy",
				Store:      store,
				Engine:     newScriptedEngine(leaseForServer(t, "203.0.113.1", srv)),
				Logger:     quietLogger(),
			})
			if err != nil {
				t.Fatalf("NewModelDiscovery() error = %v", err)
			}
			if err := worker.RunOnce(context.Background()); err == nil {
				t.Fatal("RunOnce() error = nil, want fetch failure")
			}
			if store.syncCount() != 0 {
				t.Fatalf("sync calls = %d, want 0 (errors must not be cached)", store.syncCount())
			}
		})
	}
}

func openModelTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "models.db"))
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	schema, err := os.ReadFile(filepath.Join("..", "..", "migrations", "0003_model_catalog.sql"))
	if err != nil {
		t.Fatalf("read migration error = %v", err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatalf("apply migration error = %v", err)
	}
	return db
}

func TestModelsMerge_A1(t *testing.T) {
	db := openModelTestDB(t)
	store := NewSQLModelCatalogStore(db)
	ctx := context.Background()
	first := []CatalogModel{
		{ID: "alpha", Protocol: "openai", MetadataJSON: `{"id":"alpha","created":1,"owned_by":"a"}`},
		{ID: "beta", Protocol: "openai", MetadataJSON: `{"id":"beta","created":2,"owned_by":"b"}`},
	}
	if err := store.Sync(ctx, first, 100); err != nil {
		t.Fatalf("first Sync() error = %v", err)
	}
	second := []CatalogModel{
		{ID: "beta", Protocol: "anthropic", MetadataJSON: `{"id":"beta","created":20,"owned_by":"b2"}`},
		{ID: "gamma", Protocol: "openai", MetadataJSON: `{"id":"gamma","created":3,"owned_by":"c"}`},
	}
	if err := store.Sync(ctx, second, 200); err != nil {
		t.Fatalf("second Sync() error = %v", err)
	}
	active, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(active) != 2 || active[0].ID != "beta" || active[1].ID != "gamma" {
		t.Fatalf("active models = %+v, want beta and gamma", active)
	}
	if active[0].Protocol != "anthropic" || !strings.Contains(active[0].MetadataJSON, `"owned_by":"b2"`) || active[0].DiscoveredAt != 200 {
		t.Fatalf("updated beta = %+v, want refreshed metadata/discovered_at", active[0])
	}
	var total, stale int
	if err := db.QueryRow(`SELECT COUNT(*) FROM model_catalog`).Scan(&total); err != nil {
		t.Fatalf("count model_catalog error = %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM model_catalog WHERE discovered_at = 0`).Scan(&stale); err != nil {
		t.Fatalf("count stale error = %v", err)
	}
	if total != 3 || stale != 1 {
		t.Fatalf("rows total=%d stale=%d, want 3 and 1 (unseen marked 0, not deleted)", total, stale)
	}

	if err := store.Sync(ctx, []CatalogModel{{ID: "alpha", MetadataJSON: `{"id":"alpha"}`}}, 300); err != nil {
		t.Fatalf("third Sync() error = %v", err)
	}
	active, err = store.List(ctx)
	if err != nil {
		t.Fatalf("List() after third Sync() error = %v", err)
	}
	if len(active) != 1 || active[0].ID != "alpha" || active[0].DiscoveredAt != 300 {
		t.Fatalf("active models after third Sync() = %+v, want only alpha", active)
	}
}

func newCatalogGateway(t *testing.T, store ModelCatalogStore, enabled bool, upstream UpstreamOptions) *Gateway {
	t.Helper()
	if upstream.BaseURL == "" {
		upstream = testUpstreamOptions()
	}
	gw, err := New(&fakeEngine{ip: "203.0.113.1"}, Options{
		Upstream:              upstream,
		EgressMode:            "tun",
		ModelDiscoveryEnabled: enabled,
		ModelCatalog:          store,
		Logger:                quietLogger(),
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return gw
}

func TestModelsSchemaOpenAICompatible(t *testing.T) {
	store := &memCatalogStore{models: []CatalogModel{
		{
			ID:           "alpha",
			Protocol:     "openai",
			MetadataJSON: `{"id":"alpha","object":"model","created":1700000000,"owned_by":"acme","protocol":"openai","context":128000}`,
			DiscoveredAt: 500,
		},
		{
			ID:           "beta",
			MetadataJSON: `{"id":"beta"}`,
			DiscoveredAt: 500,
		},
	}}
	gw := newCatalogGateway(t, store, true, UpstreamOptions{})

	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/models", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	var body struct {
		Object string           `json:"object"`
		Data   []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Object != "list" || len(body.Data) != 2 {
		t.Fatalf("body object/list = %q/%d, want list/2", body.Object, len(body.Data))
	}
	alpha := body.Data[0]
	if alpha["id"] != "alpha" || alpha["object"] != "model" || alpha["created"] != float64(1700000000) ||
		alpha["owned_by"] != "acme" || alpha["protocol"] != "openai" || alpha["context"] != float64(128000) {
		t.Fatalf("alpha payload = %#v", alpha)
	}
	beta := body.Data[1]
	if beta["id"] != "beta" || beta["object"] != "model" || beta["created"] != float64(500) || beta["owned_by"] != "opencode" {
		t.Fatalf("beta payload = %#v, want metadata fallbacks", beta)
	}

	rec = httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/models/alpha", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("single status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var single map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &single); err != nil {
		t.Fatalf("decode single response: %v", err)
	}
	if single["id"] != "alpha" || single["object"] != "model" || single["owned_by"] != "acme" {
		t.Fatalf("single payload = %#v", single)
	}
	if calls := store.listCalls; calls != 2 {
		t.Fatalf("catalog list calls = %d, want 2", calls)
	}
}

func TestModelsFallbackOnDiscoveryFailure_A1(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"upstream-model","object":"model","created":1,"owned_by":"upstream"}]}`)
	}))
	defer upstream.Close()
	upstreamOpts := UpstreamOptions{
		BaseURL:      upstream.URL + "/openai/v1",
		AnthropicURL: upstream.URL + "/anthropic/v1/messages",
		ModelsURL:    upstream.URL + "/models",
	}
	engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", upstream))
	store := &memCatalogStore{models: []CatalogModel{{ID: "cached", MetadataJSON: `{"id":"cached"}`, DiscoveredAt: 1}}}
	var failed atomic.Bool
	gw, err := New(engine, Options{
		Upstream:              upstreamOpts,
		EgressMode:            "proxy",
		ModelDiscoveryEnabled: true,
		ModelCatalog:          store,
		ModelDiscoveryFailed:  failed.Load,
		ProbeThresholdBytes:   1 << 20,
		Logger:                quietLogger(),
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	failed.Store(true)
	for _, path := range []string{"/v1/models", "/v1/models/cached"} {
		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "upstream-model") {
			t.Fatalf("GET %s on discovery failure = %d %s, want upstream pass-through", path, rec.Code, rec.Body.String())
		}
	}
	if calls := store.listCount(); calls != 0 {
		t.Fatalf("catalog list calls on discovery failure = %d, want 0", calls)
	}

	failed.Store(false)
	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/models", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":"cached"`) {
		t.Fatalf("GET /v1/models after recovery = %d %s, want cached list", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/models/cached", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":"cached"`) {
		t.Fatalf("GET /v1/models/cached after recovery = %d %s, want cached model", rec.Code, rec.Body.String())
	}
}

func TestModelDiscoveryFailedState_A1(t *testing.T) {
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":"down"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"alpha","protocol":"openai"}]}`)
	}))
	defer srv.Close()
	store := NewSQLModelCatalogStore(openModelTestDB(t))
	worker, err := NewModelDiscovery(ModelDiscoveryOptions{
		URL:        "http://models.test/v1/models",
		EgressMode: "proxy",
		Store:      store,
		Engine:     newScriptedEngine(leaseForServer(t, "203.0.113.1", srv)),
		Logger:     quietLogger(),
	})
	if err != nil {
		t.Fatalf("NewModelDiscovery() error = %v", err)
	}
	if worker.Failed() {
		t.Fatal("Failed() before first run = true, want false")
	}
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("initial RunOnce() error = %v", err)
	}
	if worker.Failed() {
		t.Fatal("Failed() after success = true, want false")
	}

	fail.Store(true)
	if err := worker.RunOnce(context.Background()); err == nil {
		t.Fatal("RunOnce() during fetch failure error = nil, want error")
	}
	if !worker.Failed() {
		t.Fatal("Failed() after fetch failure = false, want true")
	}
	active, err := store.List(context.Background())
	if err != nil {
		t.Fatalf("List() after failure error = %v", err)
	}
	if len(active) != 1 || active[0].ID != "alpha" {
		t.Fatalf("catalog rows after failure = %+v, want alpha retained", active)
	}

	fail.Store(false)
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("recovery RunOnce() error = %v", err)
	}
	if worker.Failed() {
		t.Fatal("Failed() after recovery = true, want false")
	}
}

func TestModelsFallbackToUpstream(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"upstream-model","object":"model","created":1,"owned_by":"upstream"}]}`)
	}))
	defer upstream.Close()
	upstreamOpts := UpstreamOptions{
		BaseURL:      upstream.URL + "/openai/v1",
		AnthropicURL: upstream.URL + "/anthropic/v1/messages",
		ModelsURL:    upstream.URL + "/models",
	}
	engine := newScriptedEngine(leaseForServer(t, "203.0.113.1", upstream))

	newGateway := func(store ModelCatalogStore, enabled bool) *Gateway {
		gw, err := New(engine, Options{
			Upstream:              upstreamOpts,
			EgressMode:            "proxy",
			ModelDiscoveryEnabled: enabled,
			ModelCatalog:          store,
			ProbeThresholdBytes:   1 << 20,
			Logger:                quietLogger(),
		})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		return gw
	}

	t.Run("empty cache falls back", func(t *testing.T) {
		gw := newGateway(&memCatalogStore{}, true)
		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/models", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "upstream-model") {
			t.Fatalf("response = %d %s, want upstream list pass-through", rec.Code, rec.Body.String())
		}
	})

	t.Run("catalog error falls back", func(t *testing.T) {
		gw := newGateway(&memCatalogStore{listErr: errors.New("db down")}, true)
		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/models", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "upstream-model") {
			t.Fatalf("response = %d %s, want upstream list pass-through", rec.Code, rec.Body.String())
		}
	})

	t.Run("id cache miss falls back to models suffix", func(t *testing.T) {
		store := &memCatalogStore{models: []CatalogModel{{ID: "cached", DiscoveredAt: 1}}}
		gw := newGateway(store, true)
		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/models/unknown", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "upstream-model") {
			t.Fatalf("response = %d %s, want upstream pass-through", rec.Code, rec.Body.String())
		}
	})

	t.Run("disabled pass-through unchanged", func(t *testing.T) {
		store := &memCatalogStore{models: []CatalogModel{{ID: "cached", DiscoveredAt: 1}}}
		gw := newGateway(store, false)
		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/models", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "upstream-model") {
			t.Fatalf("response = %d %s, want upstream pass-through when disabled", rec.Code, rec.Body.String())
		}
		if calls := store.listCalls; calls != 0 {
			t.Fatalf("catalog list calls when disabled = %d, want 0", calls)
		}
		rec = httptest.NewRecorder()
		gw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/models/cached", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "upstream-model") {
			t.Fatalf("single disabled response = %d %s, want upstream pass-through", rec.Code, rec.Body.String())
		}
	})

	mu.Lock()
	defer mu.Unlock()
	wantPaths := []string{"/models", "/models", "/models/unknown", "/models", "/models/cached"}
	if len(paths) != len(wantPaths) {
		t.Fatalf("upstream paths = %v, want %v", paths, wantPaths)
	}
	for i := range wantPaths {
		if paths[i] != wantPaths[i] {
			t.Fatalf("upstream path[%d] = %q, want %q (all: %v)", i, paths[i], wantPaths[i], paths)
		}
	}
}
