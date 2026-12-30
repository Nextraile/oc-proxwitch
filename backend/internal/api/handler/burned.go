package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"rotator/backend/internal/api/jsonapi"
	"rotator/backend/internal/api/openapi"
	"rotator/backend/internal/domain"
	"rotator/backend/internal/observability/metrics"
	"rotator/backend/internal/pool"
)

// BurnedIPStore is the burn-list operations the burned IP handler needs.
type BurnedIPStore interface {
	List(ctx context.Context, filter pool.Filter) ([]domain.BurnedIP, error)
	Purge(ctx context.Context, ip domain.IP) error
	PurgeByReason(ctx context.Context, reason domain.BurnReason) (int64, error)
	PurgeAll(ctx context.Context) (int64, error)
}

// BurnedHandlerOptions configures a BurnedHandler.
type BurnedHandlerOptions struct {
	Now func() time.Time
}

// BurnedHandler serves /api/v1/burned-ips routes.
type BurnedHandler struct {
	store   BurnedIPStore
	metrics *metrics.Metrics
	now     func() time.Time
}

// NewBurnedHandler creates a burned IP handler.
func NewBurnedHandler(store BurnedIPStore, m *metrics.Metrics, opts BurnedHandlerOptions) *BurnedHandler {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &BurnedHandler{store: store, metrics: m, now: now}
}

// List handles GET /api/v1/burned-ips.
func (h *BurnedHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	reason, perr := parseBurnReason(q)
	if perr != nil {
		writeParamError(w, perr)
		return
	}
	ascending, perr := parseSortAscending(q, "-burned-at", "burned-at", "-burned-at")
	if perr != nil {
		writeParamError(w, perr)
		return
	}
	page, size, perr := parsePagination(q)
	if perr != nil {
		writeParamError(w, perr)
		return
	}

	entries, err := h.store.List(r.Context(), pool.Filter{Reason: reason})
	if err != nil {
		if errors.Is(err, domain.ErrInvalidBurnReason) {
			writeParamError(w, &paramError{parameter: "filter[reason]", detail: err.Error()})
			return
		}
		writeInternalError(w)
		return
	}
	if ascending {
		slices.Reverse(entries)
	}

	total := len(entries)
	start, end := pageBounds(total, page, size)
	now := h.now()
	data := make([]openapi.BurnedIPResource, 0, end-start)
	for _, entry := range entries[start:end] {
		data = append(data, burnedIPResource(entry, now))
	}
	writeJSON(w, http.StatusOK, jsonapi.ListDocument(data, buildPaginationLinks(r, page, size, total), total))
}

// DeleteAll handles DELETE /api/v1/burned-ips.
func (h *BurnedHandler) DeleteAll(w http.ResponseWriter, r *http.Request) {
	reason, perr := parseBurnReason(r.URL.Query())
	if perr != nil {
		writeParamError(w, perr)
		return
	}

	var (
		count int64
		err   error
	)
	if reason != nil {
		count, err = h.store.PurgeByReason(r.Context(), *reason)
	} else {
		count, err = h.store.PurgeAll(r.Context())
	}
	if err != nil {
		if errors.Is(err, domain.ErrInvalidBurnReason) {
			writeParamError(w, &paramError{parameter: "filter[reason]", detail: err.Error()})
			return
		}
		writeInternalError(w)
		return
	}
	if h.metrics != nil {
		h.metrics.AddBurnedPurged(metrics.PurgeSourceManual, int(count))
	}
	w.WriteHeader(http.StatusNoContent)
}

// Get handles GET /api/v1/burned-ips/{id}.
func (h *BurnedHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	entries, err := h.store.List(r.Context(), pool.Filter{})
	if err != nil {
		writeInternalError(w)
		return
	}
	now := h.now()
	for _, entry := range entries {
		if string(entry.IP) == id {
			writeJSON(w, http.StatusOK, jsonapi.Document(burnedIPResource(entry, now)))
			return
		}
	}
	writeError(w, http.StatusNotFound, "not_found", "Resource not found",
		fmt.Sprintf("No burned IP with id %s", id), nil, nil)
}

// Delete handles DELETE /api/v1/burned-ips/{id}.
func (h *BurnedHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	if err := h.store.Purge(r.Context(), domain.IP(id)); err != nil {
		if errors.Is(err, domain.ErrBurnedIPNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "Resource not found",
				fmt.Sprintf("No burned IP with id %s", id), nil, nil)
			return
		}
		writeInternalError(w)
		return
	}
	if h.metrics != nil {
		h.metrics.AddBurnedPurged(metrics.PurgeSourceManual, 1)
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseBurnReason(q url.Values) (*domain.BurnReason, *paramError) {
	raw := q.Get("filter[reason]")
	if raw == "" {
		return nil, nil
	}
	reason := domain.BurnReason(raw)
	if !reason.Valid() {
		return nil, &paramError{
			parameter: "filter[reason]",
			detail:    "filter[reason] must be one of quota_exceeded, connection_failed, tls_failed, timeout, manual",
		}
	}
	return &reason, nil
}

func burnedIPResource(entry domain.BurnedIP, now time.Time) openapi.BurnedIPResource {
	remaining := int(entry.ExpiresAt.Sub(now) / time.Second)
	if remaining < 0 {
		remaining = 0
	}
	return openapi.BurnedIPResource{
		Id:   string(entry.IP),
		Type: "burned-ip",
		Attributes: &openapi.BurnedIPAttributes{
			BurnedAt:            entry.BurnedAt.UTC(),
			ExpiresAt:           entry.ExpiresAt.UTC(),
			Reason:              openapi.BurnedIPAttributesReason(entry.Reason),
			RemainingTtlSeconds: remaining,
		},
	}
}
