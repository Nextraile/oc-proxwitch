package gateway

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// Usage holds token counts parsed from an upstream response.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// UsageRecord is one persisted token usage row.
type UsageRecord struct {
	IP               string
	Model            string
	Endpoint         string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	DurationMS       int64
	CreatedAt        int64
}

// UsageTotals aggregates token usage.
type UsageTotals struct {
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
	Requests         int64
}

// ModelUsage aggregates token usage for one model.
type ModelUsage struct {
	Model            string
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
	Requests         int64
}

// RecentUsage aggregates token usage over the recent window.
type RecentUsage struct {
	TotalTokens int64
	Requests    int64
	DurationMS  int64
}

// UsageStore persists and queries token usage.
type UsageStore interface {
	Insert(ctx context.Context, record UsageRecord) error
	Today(ctx context.Context, since int64) (UsageTotals, error)
	ByModel(ctx context.Context, since int64) ([]ModelUsage, error)
	Recent(ctx context.Context, since int64) (RecentUsage, error)
}

// SQLUsageStore stores token usage in SQLite via database/sql.
type SQLUsageStore struct {
	db *sql.DB
}

// NewSQLUsageStore creates a SQL-backed usage store.
func NewSQLUsageStore(db *sql.DB) *SQLUsageStore {
	return &SQLUsageStore{db: db}
}

// Insert persists one usage record.
func (s *SQLUsageStore) Insert(ctx context.Context, record UsageRecord) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO token_usage
			(ip, model, endpoint, prompt_tokens, completion_tokens, total_tokens, duration_ms, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, record.IP, record.Model, record.Endpoint, record.PromptTokens, record.CompletionTokens,
		record.TotalTokens, record.DurationMS, record.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert token usage: %w", err)
	}
	return nil
}

// Today aggregates usage with created_at >= since (UTC midnight unix seconds).
func (s *SQLUsageStore) Today(ctx context.Context, since int64) (UsageTotals, error) {
	var totals UsageTotals
	err := s.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(prompt_tokens), 0),
			COALESCE(SUM(completion_tokens), 0),
			COALESCE(SUM(total_tokens), 0),
			COUNT(*)
		FROM token_usage
		WHERE created_at >= ?
	`, since).Scan(&totals.PromptTokens, &totals.CompletionTokens, &totals.TotalTokens, &totals.Requests)
	if err != nil {
		return UsageTotals{}, fmt.Errorf("query today token usage: %w", err)
	}
	return totals, nil
}

// ByModel aggregates usage per model with created_at >= since, ordered by model.
func (s *SQLUsageStore) ByModel(ctx context.Context, since int64) ([]ModelUsage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			COALESCE(model, ''),
			COALESCE(SUM(prompt_tokens), 0),
			COALESCE(SUM(completion_tokens), 0),
			COALESCE(SUM(total_tokens), 0),
			COUNT(*)
		FROM token_usage
		WHERE created_at >= ?
		GROUP BY model
		ORDER BY model ASC
	`, since)
	if err != nil {
		return nil, fmt.Errorf("query model token usage: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var models []ModelUsage
	for rows.Next() {
		var usage ModelUsage
		if err := rows.Scan(&usage.Model, &usage.PromptTokens, &usage.CompletionTokens, &usage.TotalTokens, &usage.Requests); err != nil {
			return nil, fmt.Errorf("scan model token usage: %w", err)
		}
		models = append(models, usage)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate model token usage: %w", err)
	}
	return models, nil
}

// Recent aggregates usage with created_at >= since (fixed recent window).
func (s *SQLUsageStore) Recent(ctx context.Context, since int64) (RecentUsage, error) {
	var recent RecentUsage
	err := s.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(total_tokens), 0),
			COUNT(*),
			COALESCE(SUM(duration_ms), 0)
		FROM token_usage
		WHERE created_at >= ?
	`, since).Scan(&recent.TotalTokens, &recent.Requests, &recent.DurationMS)
	if err != nil {
		return RecentUsage{}, fmt.Errorf("query recent token usage: %w", err)
	}
	return recent, nil
}

type usageFields struct {
	PromptTokens     *int `json:"prompt_tokens"`
	CompletionTokens *int `json:"completion_tokens"`
	TotalTokens      *int `json:"total_tokens"`
	InputTokens      *int `json:"input_tokens"`
	OutputTokens     *int `json:"output_tokens"`
}

const maxStreamUsageLineBytes = 1 << 20

type usageEnvelope struct {
	Usage    json.RawMessage `json:"usage"`
	Message  json.RawMessage `json:"message"`
	Response json.RawMessage `json:"response"`
}

type nestedUsageEnvelope struct {
	Usage json.RawMessage `json:"usage"`
}

type usageAccumulator struct {
	prompt, completion, total int
	hasPrompt, hasCompletion  bool
	hasTotal                  bool
}

func (a *usageAccumulator) merge(fields *usageFields) bool {
	changed := false
	switch {
	case fields.PromptTokens != nil:
		a.prompt = *fields.PromptTokens
		a.hasPrompt = true
		changed = true
	case fields.InputTokens != nil:
		a.prompt = *fields.InputTokens
		a.hasPrompt = true
		changed = true
	}
	switch {
	case fields.CompletionTokens != nil:
		a.completion = *fields.CompletionTokens
		a.hasCompletion = true
		changed = true
	case fields.OutputTokens != nil:
		a.completion = *fields.OutputTokens
		a.hasCompletion = true
		changed = true
	}
	if fields.TotalTokens != nil {
		a.total = *fields.TotalTokens
		a.hasTotal = true
		changed = true
	}
	return changed
}

func (a *usageAccumulator) usage() Usage {
	total := a.total
	if !a.hasTotal {
		total = a.prompt + a.completion
	}
	return Usage{
		PromptTokens:     a.prompt,
		CompletionTokens: a.completion,
		TotalTokens:      total,
	}
}

func parseUsageEnvelope(data []byte) (usageFields, bool) {
	var envelope usageEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return usageFields{}, false
	}
	var fields usageFields
	parsed := false
	merge := func(raw json.RawMessage) {
		if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return
		}
		var part usageFields
		if err := json.Unmarshal(raw, &part); err != nil {
			return
		}
		parsed = true
		if part.PromptTokens != nil {
			fields.PromptTokens = part.PromptTokens
		}
		if part.CompletionTokens != nil {
			fields.CompletionTokens = part.CompletionTokens
		}
		if part.TotalTokens != nil {
			fields.TotalTokens = part.TotalTokens
		}
		if part.InputTokens != nil {
			fields.InputTokens = part.InputTokens
		}
		if part.OutputTokens != nil {
			fields.OutputTokens = part.OutputTokens
		}
	}
	nested := func(raw json.RawMessage) json.RawMessage {
		if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return nil
		}
		var env nestedUsageEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil
		}
		return env.Usage
	}
	merge(envelope.Usage)
	merge(nested(envelope.Message))
	merge(nested(envelope.Response))
	if !parsed {
		return usageFields{}, false
	}
	return fields, true
}

// parseUsageOpenAI parses top-level usage from a non-stream upstream response.
func parseUsageOpenAI(body []byte) (Usage, bool) {
	fields, ok := parseUsageEnvelope(body)
	if !ok {
		return Usage{}, false
	}
	var acc usageAccumulator
	if !acc.merge(&fields) {
		return Usage{}, false
	}
	return acc.usage(), true
}

type streamUsageObserver struct {
	pending    []byte
	discarding bool
	acc        usageAccumulator
	found      bool
}

func (o *streamUsageObserver) Write(p []byte) (int, error) {
	n := len(p)
	if o.discarding {
		idx := bytes.IndexByte(p, '\n')
		if idx < 0 {
			return n, nil
		}
		o.discarding = false
		p = p[idx+1:]
	}
	o.pending = append(o.pending, p...)
	for {
		idx := bytes.IndexByte(o.pending, '\n')
		if idx < 0 {
			break
		}
		line := o.pending[:idx]
		o.pending = o.pending[idx+1:]
		if len(line) > maxStreamUsageLineBytes {
			continue
		}
		o.handleLine(line)
	}
	if len(o.pending) > maxStreamUsageLineBytes {
		o.pending = nil
		o.discarding = true
	}
	return n, nil
}

func (o *streamUsageObserver) handleLine(line []byte) {
	line = bytes.TrimSuffix(line, []byte("\r"))
	trimmed := bytes.TrimSpace(line)
	if !bytes.HasPrefix(trimmed, []byte("data:")) {
		return
	}
	payload := bytes.TrimSpace(trimmed[len("data:"):])
	if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
		return
	}
	fields, ok := parseUsageEnvelope(payload)
	if !ok {
		return
	}
	if o.acc.merge(&fields) {
		o.found = true
	}
}

func (o *streamUsageObserver) finish() {
	if o.discarding || len(o.pending) == 0 || len(o.pending) > maxStreamUsageLineBytes {
		o.pending = nil
		return
	}
	line := o.pending
	o.pending = nil
	o.handleLine(line)
}

func (o *streamUsageObserver) Usage() (Usage, bool) {
	o.finish()
	if !o.found {
		return Usage{}, false
	}
	return o.acc.usage(), true
}

// parseUsageStream observes fragmented SSE chunks and returns the final usage.
func parseUsageStream(chunks ...[]byte) (Usage, bool) {
	var observer streamUsageObserver
	for _, chunk := range chunks {
		_, _ = observer.Write(chunk)
	}
	return observer.Usage()
}

func usageDurationMS(duration time.Duration) int64 {
	ms := duration.Milliseconds()
	if ms < 0 {
		return 0
	}
	return ms
}

func (g *Gateway) recordUsage(ctx context.Context, ip, endpoint, model string, usage Usage, duration time.Duration) {
	if usage.TotalTokens == 0 && (usage.PromptTokens != 0 || usage.CompletionTokens != 0) {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
	g.metrics.RecordGatewayTokens(model, usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens)
	if g.opts.UsageStore == nil {
		return
	}
	record := UsageRecord{
		IP:               ip,
		Model:            model,
		Endpoint:         endpoint,
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
		TotalTokens:      usage.TotalTokens,
		DurationMS:       usageDurationMS(duration),
		CreatedAt:        time.Now().UTC().Unix(),
	}
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := g.opts.UsageStore.Insert(persistCtx, record); err != nil {
		g.logger.WarnContext(ctx, "gateway usage persist failed", "endpoint", endpoint, "error", err)
	}
}
