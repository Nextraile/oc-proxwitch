package observability

import "time"

// Status matches the OpenAPI StatusAttributes schema.
type Status struct {
	ActiveIP          *string `json:"active-ip"`
	EgressSource      string  `json:"egress-source"`
	UptimeSeconds     int64   `json:"uptime-seconds"`
	Searching         bool    `json:"searching"`
	CurrentRotationID *string `json:"current-rotation-id"`
}

// StatusState is the mutable runtime state used to build a Status.
type StatusState struct {
	ActiveIP          *string
	Searching         bool
	CurrentRotationID *string
}

// StatusBuilderOptions configures a StatusBuilder.
type StatusBuilderOptions struct {
	EgressSource string
	StartedAt    time.Time
	Now          func() time.Time
	State        func() StatusState
}

// StatusBuilder builds the current status for GET /api/v1/status.
type StatusBuilder struct {
	egressSource string
	startedAt    time.Time
	now          func() time.Time
	state        func() StatusState
}

// NewStatusBuilder creates a status builder.
func NewStatusBuilder(opts StatusBuilderOptions) *StatusBuilder {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	startedAt := opts.StartedAt
	if startedAt.IsZero() {
		startedAt = now()
	}
	state := opts.State
	if state == nil {
		state = func() StatusState { return StatusState{} }
	}
	return &StatusBuilder{
		egressSource: normalizeEgressSource(opts.EgressSource),
		startedAt:    startedAt,
		now:          now,
		state:        state,
	}
}

// Build returns the current status. ActiveIP is nil until an IP is obtained (R18).
func (b *StatusBuilder) Build() Status {
	now := b.now()
	uptime := int64(now.Sub(b.startedAt) / time.Second)
	if uptime < 0 {
		uptime = 0
	}
	state := b.state()
	return Status{
		ActiveIP:          nonEmpty(state.ActiveIP),
		EgressSource:      b.egressSource,
		UptimeSeconds:     uptime,
		Searching:         state.Searching,
		CurrentRotationID: nonEmpty(state.CurrentRotationID),
	}
}

func normalizeEgressSource(source string) string {
	switch source {
	case "warp", "manual", "unknown":
		return source
	default:
		return "unknown"
	}
}

func nonEmpty(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	v := *value
	return &v
}
