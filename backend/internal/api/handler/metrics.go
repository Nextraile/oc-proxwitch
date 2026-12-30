package handler

import (
	"net/http"

	"rotator/backend/internal/observability/metrics"
)

// MetricsHandler serves /metrics and /health.
type MetricsHandler struct {
	collector *metrics.Metrics
}

// NewMetricsHandler creates an operations handler.
func NewMetricsHandler(collector *metrics.Metrics) *MetricsHandler {
	if collector == nil {
		collector = metrics.New()
	}
	return &MetricsHandler{collector: collector}
}

// Metrics handles GET /metrics.
func (h *MetricsHandler) Metrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(h.collector.String()))
}

// Health handles GET /health.
func (h *MetricsHandler) Health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
