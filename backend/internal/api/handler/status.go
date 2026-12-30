package handler

import (
	"net/http"

	"rotator/backend/internal/api/jsonapi"
	"rotator/backend/internal/observability"
)

// StatusHandler serves GET /api/v1/status.
type StatusHandler struct {
	builder *observability.StatusBuilder
}

// NewStatusHandler creates a status handler.
func NewStatusHandler(builder *observability.StatusBuilder) *StatusHandler {
	return &StatusHandler{builder: builder}
}

// Get returns the current gateway status as a JSON:API document.
func (h *StatusHandler) Get(w http.ResponseWriter, _ *http.Request) {
	if h.builder == nil {
		writeInternalError(w)
		return
	}
	status := h.builder.Build()
	resource := map[string]any{
		"id":         "current",
		"type":       "status",
		"attributes": status,
	}
	writeJSON(w, http.StatusOK, jsonapi.Document(resource))
}
