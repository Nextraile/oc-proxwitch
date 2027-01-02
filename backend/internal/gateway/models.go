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
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"rotator/backend/internal/rotation"
)

const (
	defaultModelDiscoveryInterval = 300 * time.Second
	defaultModelDiscoveryTimeout  = 30 * time.Second
	maxModelDiscoveryBytes        = 10 << 20
	defaultOwnedBy                = "opencode"
)

var errModelDiscoveryNoDialer = errors.New("model discovery skipped: lease has no dialer in proxy mode")

// CatalogModel is one cached upstream model row.
type CatalogModel struct {
	ID           string
	Protocol     string
	MetadataJSON string
	DiscoveredAt int64
}

// ModelCatalogStore persists and serves the discovered model catalog.
type ModelCatalogStore interface {
	List(ctx context.Context) ([]CatalogModel, error)
	Sync(ctx context.Context, models []CatalogModel, discoveredAt int64) error
}

// SQLModelCatalogStore stores model rows in SQLite via database/sql.
type SQLModelCatalogStore struct {
	db *sql.DB
}

// NewSQLModelCatalogStore creates a SQL-backed model catalog store.
func NewSQLModelCatalogStore(db *sql.DB) *SQLModelCatalogStore {
	return &SQLModelCatalogStore{db: db}
}

// List returns only active rows (discovered_at > 0), ordered by id.
func (s *SQLModelCatalogStore) List(ctx context.Context) ([]CatalogModel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, COALESCE(protocol, ''), COALESCE(metadata_json, ''), COALESCE(discovered_at, 0)
		FROM model_catalog
		WHERE discovered_at > 0
		ORDER BY id
	`)
	if err != nil {
		return nil, fmt.Errorf("list model catalog: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var models []CatalogModel
	for rows.Next() {
		var model CatalogModel
		if err := rows.Scan(&model.ID, &model.Protocol, &model.MetadataJSON, &model.DiscoveredAt); err != nil {
			return nil, fmt.Errorf("scan model catalog: %w", err)
		}
		models = append(models, model)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate model catalog: %w", err)
	}
	return models, nil
}

// Sync marks unseen rows stale (discovered_at=0) and upserts the fetched set in
// one transaction. Stale rows are retained, not deleted.
func (s *SQLModelCatalogStore) Sync(ctx context.Context, models []CatalogModel, discoveredAt int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin model catalog sync: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `UPDATE model_catalog SET discovered_at = 0`); err != nil {
		return fmt.Errorf("mark stale model catalog: %w", err)
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO model_catalog (id, protocol, metadata_json, discovered_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			protocol = excluded.protocol,
			metadata_json = excluded.metadata_json,
			discovered_at = excluded.discovered_at
	`)
	if err != nil {
		return fmt.Errorf("prepare model catalog upsert: %w", err)
	}
	defer func() { _ = stmt.Close() }()
	for _, model := range models {
		if _, err := stmt.ExecContext(ctx, model.ID, model.Protocol, model.MetadataJSON, discoveredAt); err != nil {
			return fmt.Errorf("upsert model %q: %w", model.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit model catalog sync: %w", err)
	}
	return nil
}

// LeaseWaiter is the rotation engine surface used by model discovery.
type LeaseWaiter interface {
	WaitForLease(ctx context.Context, timeout time.Duration) (rotation.Lease, error)
}

// ModelDiscoveryOptions configures the periodic model discovery worker.
type ModelDiscoveryOptions struct {
	URL          string
	Interval     time.Duration
	EgressMode   string
	LeaseTimeout time.Duration
	Timeout      time.Duration
	Store        ModelCatalogStore
	Engine       LeaseWaiter
	Now          func() time.Time
	Logger       *slog.Logger
}

// ModelDiscovery fetches upstream model metadata through the active lease.
type ModelDiscovery struct {
	url          string
	interval     time.Duration
	egressMode   string
	leaseTimeout time.Duration
	timeout      time.Duration
	store        ModelCatalogStore
	engine       LeaseWaiter
	now          func() time.Time
	logger       *slog.Logger
	failed       atomic.Bool
}

// NewModelDiscovery creates a model discovery worker.
func NewModelDiscovery(opts ModelDiscoveryOptions) (*ModelDiscovery, error) {
	rawURL := strings.TrimSpace(opts.URL)
	if rawURL == "" {
		return nil, errors.New("gateway: model discovery URL is required")
	}
	if err := validateURL(rawURL); err != nil {
		return nil, fmt.Errorf("gateway: model discovery URL: %w", err)
	}
	if opts.Store == nil {
		return nil, errors.New("gateway: model discovery store is required")
	}
	if opts.Engine == nil {
		return nil, errors.New("gateway: model discovery engine is required")
	}
	interval := opts.Interval
	if interval <= 0 {
		interval = defaultModelDiscoveryInterval
	}
	leaseTimeout := opts.LeaseTimeout
	if leaseTimeout <= 0 {
		leaseTimeout = rotation.DefaultRotationWaitMax
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultModelDiscoveryTimeout
	}
	egressMode := opts.EgressMode
	if egressMode == "" {
		egressMode = "proxy"
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &ModelDiscovery{
		url:          rawURL,
		interval:     interval,
		egressMode:   egressMode,
		leaseTimeout: leaseTimeout,
		timeout:      timeout,
		store:        opts.Store,
		engine:       opts.Engine,
		now:          now,
		logger:       logger,
	}, nil
}

// Failed reports whether the most recent discovery run failed.
func (w *ModelDiscovery) Failed() bool {
	return w.failed.Load()
}

// Run performs an immediate discovery then repeats on the configured interval
// until ctx is canceled.
func (w *ModelDiscovery) Run(ctx context.Context) {
	_ = w.RunOnce(ctx)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = w.RunOnce(ctx)
		}
	}
}

// RunOnce fetches and syncs the model catalog once, logging failures as warnings.
func (w *ModelDiscovery) RunOnce(ctx context.Context) error {
	err := w.discover(ctx)
	if err != nil {
		w.failed.Store(true)
		if ctx.Err() == nil {
			w.logger.WarnContext(ctx, "model discovery failed", "error", err)
		}
		return err
	}
	w.failed.Store(false)
	return nil
}

func (w *ModelDiscovery) discover(ctx context.Context) error {
	lease, err := w.engine.WaitForLease(ctx, w.leaseTimeout)
	if err != nil {
		return fmt.Errorf("wait for lease: %w", err)
	}
	defer func() {
		if lease.Close != nil {
			_ = lease.Close()
		}
	}()

	dial := lease.DialContext
	if dial == nil {
		if w.egressMode != "tun" {
			return errModelDiscoveryNoDialer
		}
	}

	models, err := w.fetch(ctx, dial)
	if err != nil {
		return err
	}
	discoveredAt := w.now().UTC().Unix()
	if discoveredAt <= 0 {
		discoveredAt = 1
	}
	if err := w.store.Sync(ctx, models, discoveredAt); err != nil {
		return fmt.Errorf("sync model catalog: %w", err)
	}
	return nil
}

func (w *ModelDiscovery) fetch(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error)) ([]CatalogModel, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()
	transport := &http.Transport{
		DialContext:         dial,
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: w.timeout,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: w.timeout}
	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, w.url, nil)
	if err != nil {
		return nil, fmt.Errorf("build model discovery request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("model discovery request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxModelDiscoveryBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read model discovery response: %w", err)
	}
	if len(body) > maxModelDiscoveryBytes {
		return nil, errors.New("model discovery response too large")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model discovery returned HTTP %d", resp.StatusCode)
	}
	return parseModelDiscovery(body)
}

func parseModelDiscovery(body []byte) ([]CatalogModel, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, errors.New("model discovery returned empty response")
	}
	var rawItems []json.RawMessage
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &rawItems); err != nil {
			return nil, fmt.Errorf("decode model list: %w", err)
		}
	} else {
		var root map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &root); err != nil {
			return nil, fmt.Errorf("decode model list: %w", err)
		}
		rawData, ok := root["data"]
		if !ok {
			return nil, errors.New("model list missing data field")
		}
		if err := json.Unmarshal(rawData, &rawItems); err != nil {
			return nil, fmt.Errorf("decode model list data: %w", err)
		}
	}
	models := make([]CatalogModel, 0, len(rawItems))
	for _, raw := range rawItems {
		var item map[string]json.RawMessage
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, fmt.Errorf("decode model entry: %w", err)
		}
		rawID, ok := item["id"]
		if !ok {
			return nil, errors.New("model entry missing id")
		}
		var id string
		if err := json.Unmarshal(rawID, &id); err != nil {
			return nil, fmt.Errorf("decode model id: %w", err)
		}
		id = strings.TrimSpace(id)
		if id == "" {
			return nil, errors.New("model entry has empty id")
		}
		var protocol string
		if rawProtocol, ok := item["protocol"]; ok {
			_ = json.Unmarshal(rawProtocol, &protocol)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			return nil, fmt.Errorf("compact model metadata: %w", err)
		}
		models = append(models, CatalogModel{
			ID:           id,
			Protocol:     strings.TrimSpace(protocol),
			MetadataJSON: compact.String(),
		})
	}
	return models, nil
}

func openAIModelPayload(model CatalogModel) map[string]any {
	payload := make(map[string]any)
	if strings.TrimSpace(model.MetadataJSON) != "" {
		var metadata map[string]any
		if err := json.Unmarshal([]byte(model.MetadataJSON), &metadata); err == nil {
			for key, value := range metadata {
				payload[key] = value
			}
		}
	}
	payload["id"] = model.ID
	payload["object"] = "model"
	if value, ok := payload["created"]; !ok || value == nil {
		payload["created"] = model.DiscoveredAt
	}
	if value, ok := payload["owned_by"].(string); !ok || strings.TrimSpace(value) == "" {
		payload["owned_by"] = defaultOwnedBy
	}
	if model.Protocol != "" {
		if value, ok := payload["protocol"].(string); !ok || strings.TrimSpace(value) == "" {
			payload["protocol"] = model.Protocol
		}
	}
	return payload
}

func (g *Gateway) serveCachedModels(w http.ResponseWriter, r *http.Request) bool {
	if !g.opts.ModelDiscoveryEnabled || g.opts.ModelCatalog == nil || r.Method != http.MethodGet {
		return false
	}
	path := r.URL.Path
	if path != "/v1/models" && !strings.HasPrefix(path, "/v1/models/") {
		return false
	}
	if g.opts.ModelDiscoveryFailed != nil && g.opts.ModelDiscoveryFailed() {
		return false
	}
	models, err := g.opts.ModelCatalog.List(r.Context())
	if err != nil {
		g.logger.WarnContext(r.Context(), "model catalog read failed", "error", err)
		return false
	}
	if path == "/v1/models" {
		if len(models) == 0 {
			return false
		}
		data := make([]map[string]any, 0, len(models))
		for _, model := range models {
			data = append(data, openAIModelPayload(model))
		}
		writeModelsJSON(w, http.StatusOK, map[string]any{
			"object": "list",
			"data":   data,
		})
		return true
	}
	id := strings.TrimPrefix(path, "/v1/models/")
	if id == "" || strings.Contains(id, "/") {
		return false
	}
	for _, model := range models {
		if model.ID == id {
			writeModelsJSON(w, http.StatusOK, openAIModelPayload(model))
			return true
		}
	}
	return false
}

func writeModelsJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
