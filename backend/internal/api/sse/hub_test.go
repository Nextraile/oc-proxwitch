package sse

import (
	"testing"
	"time"

	"rotator/backend/internal/observability"
)

func receiveEvent(t *testing.T, ch <-chan observability.Event) observability.Event {
	t.Helper()
	select {
	case event, ok := <-ch:
		if !ok {
			t.Fatal("event channel closed")
		}
		return event
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
		return observability.Event{}
	}
}

func TestHubDefaultHeartbeatInterval(t *testing.T) {
	bus := observability.NewEventBus()
	hub, err := NewHub(bus, Options{})
	if err != nil {
		t.Fatalf("NewHub() error = %v", err)
	}
	defer hub.Close()
	if got := hub.HeartbeatInterval(); got != 30*time.Second {
		t.Fatalf("HeartbeatInterval() = %v, want 30s", got)
	}
}

func TestHubRequiresBus(t *testing.T) {
	if _, err := NewHub(nil, Options{}); err == nil {
		t.Fatal("NewHub(nil) error = nil, want error")
	}
}

func TestHubBroadcastsAndUnsubscribes(t *testing.T) {
	bus := observability.NewEventBus()
	hub, err := NewHub(bus, Options{HeartbeatInterval: time.Hour})
	if err != nil {
		t.Fatalf("NewHub() error = %v", err)
	}
	defer hub.Close()

	first := hub.Subscribe()
	second := hub.Subscribe()
	event := observability.Event{
		Name: "rotation.started",
		Data: map[string]any{"id": "rotation-1"},
	}
	bus.Publish(event)
	for i, ch := range []<-chan observability.Event{first, second} {
		got := receiveEvent(t, ch)
		if got.Name != event.Name {
			t.Fatalf("subscriber %d got %q, want %q", i, got.Name, event.Name)
		}
	}

	hub.Unsubscribe(first)
	select {
	case _, ok := <-first:
		if ok {
			t.Fatal("unsubscribed channel delivered a value")
		}
	case <-time.After(time.Second):
		t.Fatal("unsubscribed channel was not closed")
	}
	if got := hub.clientCount(); got != 1 {
		t.Fatalf("clientCount() = %d, want 1", got)
	}

	bus.Publish(observability.Event{Name: "rotation.succeeded"})
	if got := receiveEvent(t, second); got.Name != "rotation.succeeded" {
		t.Fatalf("remaining subscriber got %q", got.Name)
	}
}

func TestHubSlowSubscriberDoesNotBlockBroadcast(t *testing.T) {
	bus := observability.NewEventBus()
	hub, err := NewHub(bus, Options{HeartbeatInterval: time.Hour})
	if err != nil {
		t.Fatalf("NewHub() error = %v", err)
	}
	defer hub.Close()
	slow := hub.Subscribe()
	defer hub.Unsubscribe(slow)

	done := make(chan struct{})
	go func() {
		for i := 0; i < 10000; i++ {
			hub.Broadcast(observability.Event{Name: "heartbeat"})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Broadcast blocked on slow subscriber")
	}
	if got := receiveEvent(t, slow); got.Name != "heartbeat" {
		t.Fatalf("slow subscriber got %q, want heartbeat", got.Name)
	}
}

type spyBus struct {
	ch           chan observability.Event
	unsubscribed chan struct{}
	once         bool
}

func (b *spyBus) Subscribe() <-chan observability.Event {
	return b.ch
}

func (b *spyBus) Unsubscribe(<-chan observability.Event) {
	if !b.once {
		b.once = true
		close(b.unsubscribed)
	}
}

func TestHubCloseStopsAndClosesClients(t *testing.T) {
	bus := &spyBus{
		ch:           make(chan observability.Event),
		unsubscribed: make(chan struct{}),
	}
	hub, err := NewHub(bus, Options{HeartbeatInterval: time.Hour})
	if err != nil {
		t.Fatalf("NewHub() error = %v", err)
	}
	client := hub.Subscribe()
	hub.Close()
	hub.Close()

	select {
	case _, ok := <-client:
		if ok {
			t.Fatal("client channel remained open after Close")
		}
	case <-time.After(time.Second):
		t.Fatal("client channel was not closed on Close")
	}
	select {
	case <-bus.unsubscribed:
	case <-time.After(time.Second):
		t.Fatal("hub did not unsubscribe from event bus on Close")
	}
	if got := hub.clientCount(); got != 0 {
		t.Fatalf("clientCount() after Close = %d, want 0", got)
	}
}
