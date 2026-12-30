package observability

import (
	"reflect"
	"testing"
	"time"
)

func TestEventBusDeliversToAllSubscribers(t *testing.T) {
	bus := NewEventBus()
	first := bus.Subscribe()
	second := bus.Subscribe()
	event := Event{
		Name: "rotation.started",
		Data: map[string]any{"id": "rotation-1"},
	}

	bus.Publish(event)

	for i, ch := range []<-chan Event{first, second} {
		select {
		case got := <-ch:
			if got.Name != event.Name || !reflect.DeepEqual(got.Data, event.Data) {
				t.Fatalf("subscriber %d got %+v, want %+v", i, got, event)
			}
		case <-time.After(time.Second):
			t.Fatalf("subscriber %d received no event", i)
		}
	}

	bus.Unsubscribe(first)
	bus.Unsubscribe(first)
	select {
	case _, ok := <-first:
		if ok {
			t.Fatal("unsubscribed channel delivered a value")
		}
	case <-time.After(time.Second):
		t.Fatal("unsubscribed channel was not closed")
	}

	secondEvent := Event{Name: "rotation.succeeded", Data: "203.0.113.10"}
	bus.Publish(secondEvent)
	select {
	case got := <-second:
		if got.Name != secondEvent.Name {
			t.Fatalf("remaining subscriber got %q, want %q", got.Name, secondEvent.Name)
		}
	case <-time.After(time.Second):
		t.Fatal("remaining subscriber received no event")
	}
	bus.Unsubscribe(second)
}

func TestEventBusSlowSubscriberDoesNotBlockPublish(t *testing.T) {
	bus := NewEventBus()
	slow := bus.Subscribe()
	defer bus.Unsubscribe(slow)

	done := make(chan struct{})
	go func() {
		for i := 0; i < 10000; i++ {
			bus.Publish(Event{Name: "heartbeat"})
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Publish blocked on slow subscriber")
	}

	select {
	case _, ok := <-slow:
		if !ok {
			t.Fatal("slow subscriber channel closed unexpectedly")
		}
	case <-time.After(time.Second):
		t.Fatal("slow subscriber received no buffered event")
	}
}
