package handler

import (
	"context"
	"net/http"
	"time"
)

const usageRecentWindowSeconds = 300

// UsageTotals is the local today aggregate returned by the usage source.
type UsageTotals struct {
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
	Requests         int64
}

// UsageModel is the local per-model aggregate returned by the usage source.
type UsageModel struct {
	Model            string
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
	Requests         int64
}

// UsageRecent is the local recent-window aggregate returned by the usage source.
type UsageRecent struct {
	TotalTokens int64
	Requests    int64
	DurationMS  int64
}

// UsageOptions configures UsageHandler.
type UsageOptions struct {
	Now     func() time.Time
	Today   func(ctx context.Context, since int64) (UsageTotals, error)
	ByModel func(ctx context.Context, since int64) ([]UsageModel, error)
	Recent  func(ctx context.Context, since int64) (UsageRecent, error)
}

// UsageHandler serves GET /usage.
type UsageHandler struct {
	opts UsageOptions
}

// NewUsageHandler creates a usage handler.
func NewUsageHandler(opts UsageOptions) *UsageHandler {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &UsageHandler{opts: opts}
}

type usageTodayJSON struct {
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
	Requests         int64 `json:"requests"`
}

type usageModelJSON struct {
	Model            string `json:"model"`
	PromptTokens     int64  `json:"prompt_tokens"`
	CompletionTokens int64  `json:"completion_tokens"`
	TotalTokens      int64  `json:"total_tokens"`
	Requests         int64  `json:"requests"`
}

type usageRecentJSON struct {
	WindowSeconds   int     `json:"window_seconds"`
	TotalTokens     int64   `json:"total_tokens"`
	Requests        int64   `json:"requests"`
	TokensPerSecond float64 `json:"tokens_per_second"`
}

type usageResponse struct {
	WindowSeconds int              `json:"window_seconds"`
	GeneratedAt   string           `json:"generated_at"`
	Today         usageTodayJSON   `json:"today"`
	ByModel       []usageModelJSON `json:"by_model"`
	Recent        usageRecentJSON  `json:"recent"`
}

// Get handles GET /usage with operational token usage JSON.
func (h *UsageHandler) Get(w http.ResponseWriter, r *http.Request) {
	now := h.opts.Now().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	daySince := dayStart.Unix()
	recentSince := now.Add(-usageRecentWindowSeconds * time.Second).Unix()

	today, err := h.today(r.Context(), daySince)
	if err != nil {
		writeUsageError(w)
		return
	}
	models, err := h.byModel(r.Context(), daySince)
	if err != nil {
		writeUsageError(w)
		return
	}
	recent, err := h.recent(r.Context(), recentSince)
	if err != nil {
		writeUsageError(w)
		return
	}

	rows := make([]usageModelJSON, 0, len(models))
	for _, model := range models {
		rows = append(rows, usageModelJSON(model))
	}
	durationSeconds := float64(recent.DurationMS) / 1000.0
	if durationSeconds < 1 {
		durationSeconds = 1
	}
	writeOperationalJSON(w, http.StatusOK, usageResponse{
		WindowSeconds: usageRecentWindowSeconds,
		GeneratedAt:   now.Format(time.RFC3339),
		Today:         usageTodayJSON(today),
		ByModel:       rows,
		Recent: usageRecentJSON{
			WindowSeconds:   usageRecentWindowSeconds,
			TotalTokens:     recent.TotalTokens,
			Requests:        recent.Requests,
			TokensPerSecond: float64(recent.TotalTokens) / durationSeconds,
		},
	})
}

func (h *UsageHandler) today(ctx context.Context, since int64) (UsageTotals, error) {
	if h.opts.Today == nil {
		return UsageTotals{}, nil
	}
	return h.opts.Today(ctx, since)
}

func (h *UsageHandler) byModel(ctx context.Context, since int64) ([]UsageModel, error) {
	if h.opts.ByModel == nil {
		return nil, nil
	}
	return h.opts.ByModel(ctx, since)
}

func (h *UsageHandler) recent(ctx context.Context, since int64) (UsageRecent, error) {
	if h.opts.Recent == nil {
		return UsageRecent{}, nil
	}
	return h.opts.Recent(ctx, since)
}

func writeUsageError(w http.ResponseWriter) {
	writeOperationalJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
}
