package rotation

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/observability"
)

func readEvent(t *testing.T, ch <-chan observability.Event) (observability.Event, map[string]any) {
	t.Helper()
	select {
	case event, ok := <-ch:
		if !ok {
			t.Fatal("event channel closed")
		}
		raw, err := json.Marshal(event.Data)
		if err != nil {
			t.Fatalf("marshal event %q data: %v", event.Name, err)
		}
		var payload map[string]any
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatalf("unmarshal event %q data: %v", event.Name, err)
		}
		return event, payload
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
		return observability.Event{}, nil
	}
}

func TestEnginePublishesRotationEvents(t *testing.T) {
	store := newMemStore()
	bus := observability.NewEventBus()
	events := bus.Subscribe()
	defer bus.Unsubscribe(events)

	active := domain.IP("203.0.113.1")
	sequence := []string{"203.0.113.1", "203.0.113.2", "203.0.113.3"}
	calls := 0
	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(context.Context) (string, error) {
			if calls >= len(sequence) {
				return "", nil
			}
			ip := sequence[calls]
			calls++
			return ip, nil
		}),
		Pool: poolFunc(func(candidate, activeIP domain.IP) bool {
			return candidate != activeIP && candidate != "203.0.113.2"
		}),
		MaxAttempts: 5,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{ActiveIP: &active, Events: bus})
	rot, err := engine.TriggerWithOptions(context.Background(), TriggerOptions{
		Trigger: domain.TriggerManual,
		Note:    "event test",
	})
	if err != nil {
		t.Fatalf("TriggerWithOptions() error = %v", err)
	}
	if _, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second); err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}

	wantNames := []string{
		"rotation.started",
		"rotation.attempt",
		"rotation.attempt",
		"rotation.attempt",
		"rotation.succeeded",
		"ip.activated",
	}
	wantOutcomes := []string{"unchanged", "burned", "valid"}
	for i, wantName := range wantNames {
		event, payload := readEvent(t, events)
		if event.Name != wantName {
			t.Fatalf("event %d name = %q, want %q", i, event.Name, wantName)
		}
		switch wantName {
		case "rotation.started":
			if payload["id"] != rot.ID || payload["trigger"] != "manual" {
				t.Fatalf("rotation.started payload = %v", payload)
			}
			if _, ok := payload["started-at"].(string); !ok {
				t.Fatalf("started-at = %v, want timestamp", payload["started-at"])
			}
		case "rotation.attempt":
			outcome := wantOutcomes[0]
			wantOutcomes = wantOutcomes[1:]
			if payload["id"] != rot.ID || payload["outcome"] != outcome {
				t.Fatalf("rotation.attempt payload = %v, want outcome %q", payload, outcome)
			}
		case "rotation.succeeded":
			if payload["id"] != rot.ID || payload["new-ip"] != "203.0.113.3" || payload["attempts"] != float64(3) {
				t.Fatalf("rotation.succeeded payload = %v", payload)
			}
		case "ip.activated":
			if payload["ip"] != "203.0.113.3" {
				t.Fatalf("ip.activated payload = %v", payload)
			}
		}
	}
}

func TestEnginePublishesFailureEvent(t *testing.T) {
	store := newMemStore()
	bus := observability.NewEventBus()
	events := bus.Subscribe()
	defer bus.Unsubscribe(events)

	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "203.0.113.9", nil }),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return false }),
		MaxAttempts: 2,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{Events: bus})
	rot, err := engine.Trigger(context.Background(), domain.TriggerManual)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	if _, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second); err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}

	for _, wantName := range []string{"rotation.started", "rotation.attempt", "rotation.attempt", "rotation.failed"} {
		event, payload := readEvent(t, events)
		if event.Name != wantName {
			t.Fatalf("event name = %q, want %q", event.Name, wantName)
		}
		if wantName == "rotation.failed" {
			if payload["id"] != rot.ID || payload["attempts"] != float64(2) ||
				!strings.Contains(payload["reason"].(string), "no valid candidate") {
				t.Fatalf("rotation.failed payload = %v", payload)
			}
		}
	}
}
