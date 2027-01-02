package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"rotator/backend/internal/api/handler"
)

func TestUsageHandler_A7(t *testing.T) {
	now := time.Date(2025, 3, 10, 15, 4, 5, 0, time.UTC)
	var gotTodaySince, gotModelSince, gotRecentSince int64
	usageHandler := handler.NewUsageHandler(handler.UsageOptions{
		Now: func() time.Time { return now },
		Today: func(_ context.Context, since int64) (handler.UsageTotals, error) {
			gotTodaySince = since
			return handler.UsageTotals{PromptTokens: 100, CompletionTokens: 200, TotalTokens: 300, Requests: 3}, nil
		},
		ByModel: func(_ context.Context, since int64) ([]handler.UsageModel, error) {
			gotModelSince = since
			return []handler.UsageModel{
				{Model: "alpha", PromptTokens: 40, CompletionTokens: 60, TotalTokens: 100, Requests: 1},
				{Model: "beta", PromptTokens: 60, CompletionTokens: 140, TotalTokens: 200, Requests: 2},
			}, nil
		},
		Recent: func(_ context.Context, since int64) (handler.UsageRecent, error) {
			gotRecentSince = since
			return handler.UsageRecent{TotalTokens: 1000, Requests: 4, DurationMS: 2000}, nil
		},
	})
	rec := httptest.NewRecorder()
	usageHandler.Get(rec, httptest.NewRequest(http.MethodGet, "/usage", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	midnight := time.Date(2025, 3, 10, 0, 0, 0, 0, time.UTC).Unix()
	if gotTodaySince != midnight || gotModelSince != midnight {
		t.Fatalf("today/model since = %d/%d, want UTC midnight %d", gotTodaySince, gotModelSince, midnight)
	}
	if want := now.Add(-300 * time.Second).Unix(); gotRecentSince != want {
		t.Fatalf("recent since = %d, want %d", gotRecentSince, want)
	}

	var body struct {
		WindowSeconds int    `json:"window_seconds"`
		GeneratedAt   string `json:"generated_at"`
		Today         struct {
			PromptTokens     int64 `json:"prompt_tokens"`
			CompletionTokens int64 `json:"completion_tokens"`
			TotalTokens      int64 `json:"total_tokens"`
			Requests         int64 `json:"requests"`
		} `json:"today"`
		ByModel []struct {
			Model            string `json:"model"`
			PromptTokens     int64  `json:"prompt_tokens"`
			CompletionTokens int64  `json:"completion_tokens"`
			TotalTokens      int64  `json:"total_tokens"`
			Requests         int64  `json:"requests"`
		} `json:"by_model"`
		Recent struct {
			WindowSeconds   int     `json:"window_seconds"`
			TotalTokens     int64   `json:"total_tokens"`
			Requests        int64   `json:"requests"`
			TokensPerSecond float64 `json:"tokens_per_second"`
		} `json:"recent"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.WindowSeconds != 300 || body.GeneratedAt == "" {
		t.Fatalf("window/generated_at = %d/%q, want 300/non-empty", body.WindowSeconds, body.GeneratedAt)
	}
	if body.Today.PromptTokens != 100 || body.Today.CompletionTokens != 200 ||
		body.Today.TotalTokens != 300 || body.Today.Requests != 3 {
		t.Fatalf("today = %+v", body.Today)
	}
	if len(body.ByModel) != 2 || body.ByModel[0].Model != "alpha" || body.ByModel[1].Model != "beta" ||
		body.ByModel[1].TotalTokens != 200 || body.ByModel[1].Requests != 2 {
		t.Fatalf("by_model = %+v", body.ByModel)
	}
	if body.Recent.WindowSeconds != 300 || body.Recent.TotalTokens != 1000 ||
		body.Recent.Requests != 4 || body.Recent.TokensPerSecond != 500 {
		t.Fatalf("recent = %+v, want tokens_per_second 500 (1000 / 2s)", body.Recent)
	}
}

func TestUsageHandlerMinDurationDenominator_A7(t *testing.T) {
	usageHandler := handler.NewUsageHandler(handler.UsageOptions{
		Now: func() time.Time { return time.Date(2025, 3, 10, 15, 0, 0, 0, time.UTC) },
		Today: func(context.Context, int64) (handler.UsageTotals, error) {
			return handler.UsageTotals{}, nil
		},
		ByModel: func(context.Context, int64) ([]handler.UsageModel, error) {
			return nil, nil
		},
		Recent: func(context.Context, int64) (handler.UsageRecent, error) {
			return handler.UsageRecent{TotalTokens: 50, Requests: 1, DurationMS: 500}, nil
		},
	})
	rec := httptest.NewRecorder()
	usageHandler.Get(rec, httptest.NewRequest(http.MethodGet, "/usage", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		ByModel []any `json:"by_model"`
		Recent  struct {
			TokensPerSecond float64 `json:"tokens_per_second"`
		} `json:"recent"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.ByModel == nil {
		t.Fatal("by_model = nil, want JSON empty array")
	}
	if body.Recent.TokensPerSecond != 50 {
		t.Fatalf("tokens_per_second = %v, want 50 (duration floor 1s)", body.Recent.TokensPerSecond)
	}
}

func TestUsageHandlerStoreError_A7(t *testing.T) {
	usageHandler := handler.NewUsageHandler(handler.UsageOptions{
		Today: func(context.Context, int64) (handler.UsageTotals, error) {
			return handler.UsageTotals{}, errors.New("database down")
		},
	})
	rec := httptest.NewRecorder()
	usageHandler.Get(rec, httptest.NewRequest(http.MethodGet, "/usage", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if body := rec.Body.String(); !json.Valid([]byte(body)) {
		t.Fatalf("error body %q is not JSON", body)
	}
}
