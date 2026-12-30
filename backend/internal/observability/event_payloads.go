package observability

import (
	"time"

	"rotator/backend/internal/domain"
)

// Event names defined by docs/spec/architecture/sse.md and OpenAPI.
const (
	EventRotationStarted   = "rotation.started"
	EventRotationAttempt   = "rotation.attempt"
	EventRotationSucceeded = "rotation.succeeded"
	EventRotationFailed    = "rotation.failed"
	EventIPActivated       = "ip.activated"
	EventIPBurned          = "ip.burned"
	EventIPPurged          = "ip.purged"
	EventHeartbeat         = "heartbeat"
)

type rotationStartedPayload struct {
	ID        string    `json:"id"`
	Trigger   string    `json:"trigger"`
	StartedAt time.Time `json:"started-at"`
}

type rotationAttemptPayload struct {
	ID        string `json:"id"`
	Attempt   int    `json:"attempt"`
	Outcome   string `json:"outcome"`
	Candidate string `json:"candidate"`
}

type rotationSucceededPayload struct {
	ID       string `json:"id"`
	NewIP    string `json:"new-ip"`
	Attempts int    `json:"attempts"`
}

type rotationFailedPayload struct {
	ID       string `json:"id"`
	Attempts int    `json:"attempts"`
	Reason   string `json:"reason"`
}

type ipActivatedPayload struct {
	IP string `json:"ip"`
}

type ipBurnedPayload struct {
	IP        string    `json:"ip"`
	Reason    string    `json:"reason"`
	ExpiresAt time.Time `json:"expires-at"`
}

type ipPurgedPayload struct {
	IP     string `json:"ip,omitempty"`
	Reason string `json:"reason,omitempty"`
	Source string `json:"source"`
}

// NewRotationStartedEvent builds a rotation.started event.
func NewRotationStartedEvent(id string, trigger domain.Trigger, startedAt time.Time) Event {
	return Event{
		Name: EventRotationStarted,
		Data: rotationStartedPayload{
			ID:        id,
			Trigger:   string(trigger),
			StartedAt: startedAt.UTC(),
		},
	}
}

// NewRotationAttemptEvent builds a rotation.attempt event.
func NewRotationAttemptEvent(id string, attempt int, outcome, candidate string) Event {
	return Event{
		Name: EventRotationAttempt,
		Data: rotationAttemptPayload{
			ID:        id,
			Attempt:   attempt,
			Outcome:   outcome,
			Candidate: candidate,
		},
	}
}

// NewRotationSucceededEvent builds a rotation.succeeded event.
func NewRotationSucceededEvent(id, newIP string, attempts int) Event {
	return Event{
		Name: EventRotationSucceeded,
		Data: rotationSucceededPayload{
			ID:       id,
			NewIP:    newIP,
			Attempts: attempts,
		},
	}
}

// NewRotationFailedEvent builds a rotation.failed event.
func NewRotationFailedEvent(id string, attempts int, reason string) Event {
	return Event{
		Name: EventRotationFailed,
		Data: rotationFailedPayload{
			ID:       id,
			Attempts: attempts,
			Reason:   reason,
		},
	}
}

// NewIPActivatedEvent builds an ip.activated event.
func NewIPActivatedEvent(ip string) Event {
	return Event{Name: EventIPActivated, Data: ipActivatedPayload{IP: ip}}
}

// NewIPBurnedEvent builds an ip.burned event.
func NewIPBurnedEvent(entry domain.BurnedIP) Event {
	return Event{
		Name: EventIPBurned,
		Data: ipBurnedPayload{
			IP:        string(entry.IP),
			Reason:    string(entry.Reason),
			ExpiresAt: entry.ExpiresAt.UTC(),
		},
	}
}

// NewIPPurgedEvent builds an ip.purged event.
func NewIPPurgedEvent(ip *domain.IP, reason *domain.BurnReason, source string) Event {
	payload := ipPurgedPayload{Source: source}
	if ip != nil {
		payload.IP = string(*ip)
	}
	if reason != nil {
		payload.Reason = string(*reason)
	}
	return Event{Name: EventIPPurged, Data: payload}
}
