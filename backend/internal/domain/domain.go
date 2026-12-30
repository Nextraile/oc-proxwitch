package domain

import "time"

// IP is an egress IP address or proxy endpoint identifier.
type IP string

// BurnReason identifies why an IP was added to the burn list.
type BurnReason string

const (
	BurnReasonQuotaExceeded    BurnReason = "quota_exceeded"
	BurnReasonConnectionFailed BurnReason = "connection_failed"
	BurnReasonTLSFailed        BurnReason = "tls_failed"
	BurnReasonTimeout          BurnReason = "timeout"
	BurnReasonManual           BurnReason = "manual"
)

// Valid reports whether r is one of the supported burn reasons.
func (r BurnReason) Valid() bool {
	switch r {
	case BurnReasonQuotaExceeded, BurnReasonConnectionFailed, BurnReasonTLSFailed, BurnReasonTimeout, BurnReasonManual:
		return true
	default:
		return false
	}
}

// TTL returns the default burn duration for the reason.
func (r BurnReason) TTL() time.Duration {
	switch r {
	case BurnReasonQuotaExceeded:
		return 24 * time.Hour
	case BurnReasonConnectionFailed:
		return 10 * time.Minute
	case BurnReasonTLSFailed:
		return 10 * time.Minute
	case BurnReasonTimeout:
		return 2 * time.Minute
	case BurnReasonManual:
		return 24 * time.Hour
	default:
		return 0
	}
}

// RotationStatus is the lifecycle state of a rotation job.
type RotationStatus string

const (
	RotationStatusPending   RotationStatus = "pending"
	RotationStatusSearching RotationStatus = "searching"
	RotationStatusSucceeded RotationStatus = "succeeded"
	RotationStatusFailed    RotationStatus = "failed"
)

// Valid reports whether s is a supported rotation status.
func (s RotationStatus) Valid() bool {
	switch s {
	case RotationStatusPending, RotationStatusSearching, RotationStatusSucceeded, RotationStatusFailed:
		return true
	default:
		return false
	}
}

// Trigger identifies what initiated a rotation.
type Trigger string

const (
	TriggerReactive Trigger = "reactive"
	TriggerManual   Trigger = "manual"
)

// Valid reports whether t is a supported trigger.
func (t Trigger) Valid() bool {
	return t == TriggerReactive || t == TriggerManual
}

// Rotation is an asynchronous rotation job.
type Rotation struct {
	ID             string
	Trigger        Trigger
	Status         RotationStatus
	Attempts       int
	ActiveIPBefore *IP
	ActiveIPAfter  *IP
	StartedAt      time.Time
	CompletedAt    *time.Time
	Note           string
	Error          *RotationError
}

// BurnedIP is an entry in the burn list.
type BurnedIP struct {
	IP        IP
	Reason    BurnReason
	BurnedAt  time.Time
	ExpiresAt time.Time
}

// RotationErrorCode identifies a terminal rotation failure.
type RotationErrorCode string

const (
	RotationErrorMaxAttemptsExhausted RotationErrorCode = "max_attempts_exhausted"
	RotationErrorEgressSourceFailed   RotationErrorCode = "egress_source_failed"
)

// Valid reports whether c is a supported rotation error code.
func (c RotationErrorCode) Valid() bool {
	return c == RotationErrorMaxAttemptsExhausted || c == RotationErrorEgressSourceFailed
}

// RotationError is the failure recorded on a rotation job.
type RotationError struct {
	Code    RotationErrorCode
	Message string
}

func (e RotationError) Error() string {
	return e.Message
}
