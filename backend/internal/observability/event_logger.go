package observability

import (
	"context"
	"log/slog"
	"strings"
	"sync"

	"rotator/backend/internal/domain"
)

// StartEventLogger subscribes to bus and writes rotation and pool events to logger.
// The returned stop function unsubscribes and drains pending events before returning.
func StartEventLogger(ctx context.Context, bus EventBus, logger *slog.Logger) func() {
	if bus == nil || logger == nil {
		return func() {}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	events := bus.Subscribe()
	stopCh := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer bus.Unsubscribe(events)
		for {
			select {
			case <-ctx.Done():
				drainEvents(events, logger)
				return
			case <-stopCh:
				drainEvents(events, logger)
				return
			case event, ok := <-events:
				if !ok {
					return
				}
				logEvent(logger, event)
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stopCh)
			<-done
		})
	}
}

func drainEvents(events <-chan Event, logger *slog.Logger) {
	for {
		select {
		case event, ok := <-events:
			if !ok {
				return
			}
			logEvent(logger, event)
		default:
			return
		}
	}
}

func logEvent(logger *slog.Logger, event Event) {
	switch payload := event.Data.(type) {
	case rotationStartedPayload:
		logger.Info("rotation started", "event", event.Name, "rotation_id", payload.ID, "trigger", payload.Trigger)
	case rotationAttemptPayload:
		logger.Info("rotation attempt", "event", event.Name, "rotation_id", payload.ID, "attempt", payload.Attempt, "outcome", payload.Outcome, "candidate", payload.Candidate)
	case rotationSucceededPayload:
		logger.Info("rotation succeeded", "event", event.Name, "rotation_id", payload.ID, "new_ip", payload.NewIP, "attempts", payload.Attempts)
	case rotationFailedPayload:
		msg := "rotation failed"
		if strings.Contains(payload.Reason, domain.ErrEgressSourceFailed.Error()) {
			msg = "egress failure"
		}
		logger.Error(msg, "event", event.Name, "rotation_id", payload.ID, "attempts", payload.Attempts, "reason", payload.Reason)
	case ipActivatedPayload:
		logger.Info("ip activated", "event", event.Name, "ip", payload.IP)
	case ipBurnedPayload:
		logger.Warn("ip burned", "event", event.Name, "ip", payload.IP, "reason", payload.Reason, "expires_at", payload.ExpiresAt)
	case ipPurgedPayload:
		logger.Info("ip purged", "event", event.Name, "ip", payload.IP, "reason", payload.Reason, "source", payload.Source)
	default:
		if event.Name != EventHeartbeat {
			logger.Debug("event", "event", event.Name)
		}
	}
}
