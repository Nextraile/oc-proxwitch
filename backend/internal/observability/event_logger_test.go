package observability

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"rotator/backend/internal/domain"
)

func TestEventLoggerSubscribesRotationAndBurnEvents(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	bus := NewEventBus()
	stop := StartEventLogger(context.Background(), bus, logger)

	now := time.Now().UTC()
	burnedIP := domain.IP("203.0.113.1")
	burnReason := domain.BurnReasonQuotaExceeded
	bus.Publish(NewRotationStartedEvent("rot-1", domain.TriggerReactive, now))
	bus.Publish(NewRotationAttemptEvent("rot-1", 1, "burned", "203.0.113.1"))
	bus.Publish(NewRotationSucceededEvent("rot-1", "203.0.113.2", 2))
	bus.Publish(NewIPActivatedEvent("203.0.113.2"))
	bus.Publish(NewIPBurnedEvent(domain.BurnedIP{IP: "203.0.113.1", Reason: domain.BurnReasonQuotaExceeded, ExpiresAt: now}))
	bus.Publish(NewIPPurgedEvent(&burnedIP, &burnReason, "ttl"))
	bus.Publish(NewRotationFailedEvent("rot-2", 3, domain.ErrEgressSourceFailed.Error()))
	stop()

	text := logs.String()
	for _, want := range []string{
		"event=rotation.started",
		"event=rotation.attempt",
		"event=rotation.succeeded",
		"event=ip.activated",
		"event=ip.burned",
		"event=ip.purged",
		"event=rotation.failed",
		"egress source failed",
		"ip=203.0.113.1",
		"ip=203.0.113.2",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rotation log missing %q:\n%s", want, text)
		}
	}
	if !strings.Contains(text, "egress failure") {
		t.Fatalf("rotation log missing egress failure entry:\n%s", text)
	}

	before := logs.Len()
	bus.Publish(NewIPActivatedEvent("203.0.113.9"))
	if logs.Len() != before {
		t.Fatalf("event logger logged after stop:\n%s", logs.String())
	}
}
