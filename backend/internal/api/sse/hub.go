package sse

import (
	"errors"
	"sync"
	"time"

	"rotator/backend/internal/observability"
)

const (
	// DefaultHeartbeatInterval is the SSE heartbeat period required by the spec.
	DefaultHeartbeatInterval = 30 * time.Second
	defaultClientBuffer      = 32
)

// EventBus is the publish/subscribe source consumed by the SSE hub.
type EventBus interface {
	Subscribe() <-chan observability.Event
	Unsubscribe(ch <-chan observability.Event)
}

// Options configures a Hub.
type Options struct {
	HeartbeatInterval time.Duration
}

// Hub subscribes to the event bus and fans events out to SSE clients.
type Hub struct {
	bus               EventBus
	heartbeatInterval time.Duration

	mu      sync.RWMutex
	clients map[<-chan observability.Event]chan observability.Event
	closed  bool

	stopCh    chan struct{}
	doneCh    chan struct{}
	closeOnce sync.Once
}

// NewHub creates a hub subscribed to bus.
func NewHub(bus EventBus, opts Options) (*Hub, error) {
	if bus == nil {
		return nil, errors.New("sse: event bus is required")
	}
	interval := opts.HeartbeatInterval
	if interval <= 0 {
		interval = DefaultHeartbeatInterval
	}
	h := &Hub{
		bus:               bus,
		heartbeatInterval: interval,
		clients:           make(map[<-chan observability.Event]chan observability.Event),
		stopCh:            make(chan struct{}),
		doneCh:            make(chan struct{}),
	}
	upstream := bus.Subscribe()
	go h.run(upstream)
	return h, nil
}

func (h *Hub) run(upstream <-chan observability.Event) {
	defer close(h.doneCh)
	defer h.bus.Unsubscribe(upstream)
	for {
		select {
		case <-h.stopCh:
			return
		case event, ok := <-upstream:
			if !ok {
				return
			}
			h.Broadcast(event)
		}
	}
}

// HeartbeatInterval returns the configured heartbeat period.
func (h *Hub) HeartbeatInterval() time.Duration {
	return h.heartbeatInterval
}

// Subscribe registers a client and returns its event channel.
func (h *Hub) Subscribe() <-chan observability.Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		ch := make(chan observability.Event)
		close(ch)
		return ch
	}
	ch := make(chan observability.Event, defaultClientBuffer)
	h.clients[ch] = ch
	return ch
}

// Unsubscribe removes a client and closes its channel.
func (h *Hub) Unsubscribe(ch <-chan observability.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if sub, ok := h.clients[ch]; ok {
		delete(h.clients, ch)
		close(sub)
	}
}

// Broadcast delivers event to every subscribed client without blocking.
func (h *Hub) Broadcast(event observability.Event) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, ch := range h.clients {
		select {
		case ch <- event:
		default:
		}
	}
}

// Close stops the hub, unsubscribes from the bus, and closes client channels.
func (h *Hub) Close() {
	h.closeOnce.Do(func() {
		close(h.stopCh)
		<-h.doneCh
		h.mu.Lock()
		h.closed = true
		for key, ch := range h.clients {
			delete(h.clients, key)
			close(ch)
		}
		h.mu.Unlock()
	})
}

func (h *Hub) clientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}
