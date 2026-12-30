package sse

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"rotator/backend/internal/observability"
)

type heartbeatPayload struct {
	Timestamp time.Time `json:"timestamp"`
}

// HandlerOptions configures a Handler.
type HandlerOptions struct {
	Now func() time.Time
}

// Handler streams hub events as Server-Sent Events.
type Handler struct {
	hub *Hub
	now func() time.Time
}

// NewHandler creates an SSE HTTP handler.
func NewHandler(hub *Hub, opts HandlerOptions) *Handler {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Handler{hub: hub, now: now}
}

// ServeHTTP handles GET /api/v1/events.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.hub == nil {
		http.Error(w, "sse unavailable", http.StatusInternalServerError)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	events := h.hub.Subscribe()
	defer h.hub.Unsubscribe(events)

	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	heartbeat := time.NewTicker(h.hub.HeartbeatInterval())
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case event, ok := <-events:
			if !ok {
				return
			}
			if err := writeEvent(w, event.Name, event.Data); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if err := writeEvent(w, observability.EventHeartbeat, heartbeatPayload{Timestamp: h.now().UTC()}); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeEvent(w io.Writer, name string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("sse: encode %q payload: %w", name, err)
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, payload); err != nil {
		return fmt.Errorf("sse: write %q event: %w", name, err)
	}
	return nil
}
