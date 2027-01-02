package rotation

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/egress"
	"rotator/backend/internal/observability"
)

const (
	DefaultRotationWaitMax = 15 * time.Second
	DefaultFailureCooldown = 300 * time.Second
)

// ErrNoLease is returned when no active egress lease is available.
var ErrNoLease = errors.New("rotation: no active lease")

// ErrStreamWaitTimeout is returned when rotation waits too long for active streams to finish.
var ErrStreamWaitTimeout = errors.New("rotation: timed out waiting for active streams")

// ErrFailureCooldown is returned when a rotation is requested during failure cooldown (R22).
var ErrFailureCooldown = errors.New("rotation: failure cooldown active")

// Burner records a burned IP synchronously.
type Burner interface {
	Burn(ctx context.Context, ip domain.IP, reason domain.BurnReason) error
}

// Store persists rotation jobs.
type Store interface {
	Insert(ctx context.Context, rot domain.Rotation) error
	Update(ctx context.Context, rot domain.Rotation) error
	Get(ctx context.Context, id string) (domain.Rotation, error)
}

// EngineOptions configures an Engine.
type EngineOptions struct {
	ActiveIP            *domain.IP
	Burner              Burner
	Now                 func() time.Time
	Events              observability.EventBus
	RotationWaitMax     time.Duration
	FailureCooldown     time.Duration
	OnRotationSucceeded func()
}

// LeaseSnapshot is a point-in-time view of the active egress lease.
type LeaseSnapshot struct {
	IP            string
	Source        string
	AcquiredAt    time.Time
	HasLease      bool
	HasDialer     bool
	TraceChecked  bool
	TraceVerified bool
}

// Engine serializes rotation jobs (R4) and exposes bounded waiting (R17).
type Engine struct {
	store               Store
	search              *Searcher
	now                 func() time.Time
	events              observability.EventBus
	burner              Burner
	rotationWaitMax     time.Duration
	failureCooldown     time.Duration
	onRotationSucceeded func()

	mu              sync.Mutex
	active          *job
	currentLease    egress.Lease
	hasLease        bool
	acquiredAt      time.Time
	lastFailureTime time.Time

	streamMu      sync.Mutex
	activeStreams atomic.Int32
	streamIdle    chan struct{}
}

type job struct {
	id      string
	done    chan struct{}
	current domain.Rotation
}

// NewEngine creates a rotation engine.
func NewEngine(store Store, search *Searcher, opts EngineOptions) (*Engine, error) {
	if store == nil {
		return nil, fmt.Errorf("rotation: store is required")
	}
	if search == nil {
		return nil, fmt.Errorf("rotation: searcher is required")
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	waitMax := opts.RotationWaitMax
	if waitMax <= 0 {
		waitMax = DefaultRotationWaitMax
	}
	failureCooldown := opts.FailureCooldown
	if failureCooldown <= 0 {
		failureCooldown = DefaultFailureCooldown
	}
	streamIdle := make(chan struct{})
	close(streamIdle)
	engine := &Engine{
		store:               store,
		search:              search,
		now:                 now,
		events:              opts.Events,
		burner:              opts.Burner,
		rotationWaitMax:     waitMax,
		failureCooldown:     failureCooldown,
		onRotationSucceeded: opts.OnRotationSucceeded,
		streamIdle:          streamIdle,
	}
	if opts.ActiveIP != nil {
		engine.currentLease = egress.Lease{IP: string(*opts.ActiveIP)}
		engine.hasLease = true
		engine.acquiredAt = now().UTC()
	}
	return engine, nil
}

// TriggerOptions configures a rotation job.
type TriggerOptions struct {
	Trigger domain.Trigger
	Note    string
}

// Trigger starts an asynchronous rotation job, or returns ErrRotationInProgress (R4).
func (e *Engine) Trigger(ctx context.Context, trigger domain.Trigger) (domain.Rotation, error) {
	return e.TriggerWithOptions(ctx, TriggerOptions{Trigger: trigger})
}

// TriggerWithOptions starts an asynchronous rotation job with optional audit metadata.
func (e *Engine) TriggerWithOptions(ctx context.Context, opts TriggerOptions) (domain.Rotation, error) {
	return e.triggerWithOptions(ctx, opts, true)
}

func (e *Engine) triggerWithOptions(ctx context.Context, opts TriggerOptions, waitStreams bool) (domain.Rotation, error) {
	if !opts.Trigger.Valid() {
		return domain.Rotation{}, domain.ErrInvalidTrigger
	}
	if utf8.RuneCountInString(opts.Note) > 500 {
		return domain.Rotation{}, domain.ErrNoteTooLong
	}
	if e.failureCooldownActive() {
		return domain.Rotation{}, ErrFailureCooldown
	}

	e.mu.Lock()
	if e.active != nil {
		current := cloneRotation(e.active.current)
		e.mu.Unlock()
		return current, domain.ErrRotationInProgress
	}
	e.mu.Unlock()
	if waitStreams {
		if err := e.waitForActiveStreams(ctx); err != nil {
			return domain.Rotation{}, err
		}
	}

	id, err := newUUID()
	if err != nil {
		return domain.Rotation{}, err
	}
	now := e.now().UTC()

	e.mu.Lock()
	if e.active != nil {
		current := cloneRotation(e.active.current)
		e.mu.Unlock()
		return current, domain.ErrRotationInProgress
	}
	rot := domain.Rotation{
		ID:             id,
		Trigger:        opts.Trigger,
		Status:         domain.RotationStatusPending,
		ActiveIPBefore: e.activeIPLocked(),
		StartedAt:      now,
		Note:           opts.Note,
	}
	jobCtx := context.WithoutCancel(ctx)
	if err := e.store.Insert(jobCtx, rot); err != nil {
		e.mu.Unlock()
		return domain.Rotation{}, err
	}
	j := &job{id: id, done: make(chan struct{}), current: cloneRotation(rot)}
	e.active = j
	e.mu.Unlock()

	e.publish(observability.NewRotationStartedEvent(rot.ID, rot.Trigger, rot.StartedAt))
	go e.run(jobCtx, j)
	return rot, nil
}

// StreamStarted marks an active SSE stream that rotations must wait for (R3).
func (e *Engine) StreamStarted() {
	e.streamMu.Lock()
	defer e.streamMu.Unlock()
	if e.activeStreams.Add(1) == 1 {
		e.streamIdle = make(chan struct{})
	}
}

// StreamFinished marks an SSE stream finished (R3). Callers must balance each StreamStarted once.
func (e *Engine) StreamFinished() {
	e.streamMu.Lock()
	defer e.streamMu.Unlock()
	if e.activeStreams.Add(-1) == 0 {
		close(e.streamIdle)
	}
}

// ActiveStreams returns the number of active SSE streams.
func (e *Engine) ActiveStreams() int32 {
	return e.activeStreams.Load()
}

func (e *Engine) failureCooldownActive() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.failureCooldownActiveLocked()
}

func (e *Engine) failureCooldownActiveLocked() bool {
	if e.lastFailureTime.IsZero() {
		return false
	}
	return e.now().UTC().Sub(e.lastFailureTime) < e.failureCooldown
}

func (e *Engine) waitForActiveStreams(ctx context.Context) error {
	timer := time.NewTimer(e.rotationWaitMax)
	defer timer.Stop()
	for {
		e.streamMu.Lock()
		if e.activeStreams.Load() == 0 {
			e.streamMu.Unlock()
			return nil
		}
		idle := e.streamIdle
		e.streamMu.Unlock()

		select {
		case <-idle:
		case <-timer.C:
			return ErrStreamWaitTimeout
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (e *Engine) publish(event observability.Event) {
	if e.events != nil {
		e.events.Publish(event)
	}
}

// CurrentRotationID returns the active rotation job ID, or empty when idle.
func (e *Engine) CurrentRotationID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active == nil {
		return ""
	}
	return e.active.id
}

// ActiveIP returns the current active IP, or nil before the first successful rotation (R18).
func (e *Engine) ActiveIP() *domain.IP {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.activeIPLocked()
}

// LeaseStatus returns a snapshot of the active lease for health reporting.
func (e *Engine) LeaseStatus() LeaseSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.hasLease {
		return LeaseSnapshot{}
	}
	return LeaseSnapshot{
		IP:            e.currentLease.IP,
		Source:        e.currentLease.Source,
		AcquiredAt:    e.acquiredAt,
		HasLease:      true,
		HasDialer:     e.currentLease.DialContext != nil,
		TraceChecked:  e.currentLease.TraceChecked,
		TraceVerified: e.currentLease.TraceVerified,
	}
}

func (e *Engine) activeIPLocked() *domain.IP {
	if !e.hasLease {
		return nil
	}
	ip := domain.IP(e.currentLease.IP)
	return &ip
}

// WaitForLease returns the active lease. If a rotation is in progress, it waits
// up to timeout. If no lease is available (startup or failed rotation), it
// returns ErrNoLease. A wait timeout returns context.DeadlineExceeded.
func (e *Engine) WaitForLease(ctx context.Context, timeout time.Duration) (egress.Lease, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		e.mu.Lock()
		if e.active == nil {
			if !e.hasLease {
				e.mu.Unlock()
				return egress.Lease{}, ErrNoLease
			}
			lease := e.currentLease
			e.mu.Unlock()
			return lease, nil
		}
		done := e.active.done
		e.mu.Unlock()

		select {
		case <-done:
		case <-timer.C:
			return egress.Lease{}, context.DeadlineExceeded
		case <-ctx.Done():
			return egress.Lease{}, ctx.Err()
		}
	}
}

// BurnAndRotateAsync burns the IP synchronously, then starts an asynchronous
// rotation without waiting for it. An already-active rotation is accepted.
func (e *Engine) BurnAndRotateAsync(ctx context.Context, ip string, reason domain.BurnReason) error {
	if e.burner == nil {
		return fmt.Errorf("rotation: burner is required")
	}
	if e.failureCooldownActive() {
		return ErrFailureCooldown
	}
	if err := e.waitForActiveStreams(ctx); err != nil {
		return err
	}

	e.mu.Lock()
	if e.failureCooldownActiveLocked() {
		e.mu.Unlock()
		return ErrFailureCooldown
	}
	if err := e.burner.Burn(ctx, domain.IP(ip), reason); err != nil {
		e.mu.Unlock()
		return err
	}
	var oldLease egress.Lease
	hadLease := false
	if e.hasLease && e.currentLease.IP == ip {
		oldLease = e.currentLease
		e.currentLease = egress.Lease{}
		e.hasLease = false
		e.acquiredAt = time.Time{}
		hadLease = true
	}
	e.mu.Unlock()
	if hadLease {
		_ = closeLease(oldLease)
	}

	if _, err := e.triggerWithOptions(ctx, TriggerOptions{Trigger: domain.TriggerReactive}, false); err != nil {
		if errors.Is(err, domain.ErrRotationInProgress) {
			return nil
		}
		return err
	}
	return nil
}

// WaitForCompletion waits for a rotation, returning context.DeadlineExceeded after timeout (R17).
func (e *Engine) WaitForCompletion(ctx context.Context, id string, timeout time.Duration) (domain.Rotation, error) {
	e.mu.Lock()
	var done <-chan struct{}
	if e.active != nil && e.active.id == id {
		done = e.active.done
	}
	e.mu.Unlock()

	if done == nil {
		return e.load(ctx, id)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return e.load(context.WithoutCancel(ctx), id)
	case <-timer.C:
		select {
		case <-done:
			return e.load(context.WithoutCancel(ctx), id)
		default:
		}
		rot, err := e.load(context.WithoutCancel(ctx), id)
		if err != nil {
			return domain.Rotation{}, err
		}
		return rot, context.DeadlineExceeded
	case <-ctx.Done():
		rot, err := e.load(context.WithoutCancel(ctx), id)
		if err != nil {
			return domain.Rotation{}, err
		}
		return rot, ctx.Err()
	}
}

func (e *Engine) run(ctx context.Context, j *job) {
	e.mu.Lock()
	rot := cloneRotation(j.current)
	activeBefore := e.activeIPLocked()
	e.mu.Unlock()

	rot.Status = domain.RotationStatusSearching
	if err := e.store.Update(ctx, rot); err == nil {
		e.setCurrent(j, rot)
	}

	var active domain.IP
	if activeBefore != nil {
		active = *activeBefore
	}
	candidate, attempts, searchErr := e.search.SearchWithObserver(ctx, active, func(attempt Attempt) {
		e.publish(observability.NewRotationAttemptEvent(
			rot.ID, attempt.Attempt, string(attempt.Outcome), string(attempt.Candidate),
		))
	})
	now := e.now().UTC()
	rot.Attempts = attempts
	rot.CompletedAt = &now

	if searchErr == nil {
		candidateIP := domain.IP(candidate.IP)
		rot.Status = domain.RotationStatusSucceeded
		rot.ActiveIPAfter = cloneIP(&candidateIP)
		if err := e.store.Update(ctx, rot); err == nil {
			e.mu.Lock()
			e.lastFailureTime = time.Time{}
			oldLease := e.currentLease
			hadOldLease := e.hasLease
			e.currentLease = candidate
			e.hasLease = true
			e.acquiredAt = now
			e.mu.Unlock()
			if hadOldLease {
				_ = closeLease(oldLease)
			}
		} else {
			_ = closeLease(candidate)
			e.mu.Lock()
			e.lastFailureTime = time.Time{}
			e.mu.Unlock()
		}
		e.publish(observability.NewRotationSucceededEvent(rot.ID, string(candidateIP), attempts))
		e.publish(observability.NewIPActivatedEvent(string(candidateIP)))
	} else {
		code := domain.RotationErrorEgressSourceFailed
		if errors.Is(searchErr, domain.ErrNoValidCandidate) {
			code = domain.RotationErrorMaxAttemptsExhausted
		}
		rot.Status = domain.RotationStatusFailed
		rot.Error = &domain.RotationError{Code: code, Message: searchErr.Error()}
		_ = e.store.Update(ctx, rot)
		e.mu.Lock()
		e.lastFailureTime = now
		e.mu.Unlock()
		reason := searchErr.Error()
		if reason == "" {
			reason = string(code)
		}
		e.publish(observability.NewRotationFailedEvent(rot.ID, attempts, reason))
	}

	e.finish(j, rot)
	if rot.Status == domain.RotationStatusSucceeded && e.onRotationSucceeded != nil {
		e.onRotationSucceeded()
	}
}

func (e *Engine) setCurrent(j *job, rot domain.Rotation) {
	e.mu.Lock()
	j.current = cloneRotation(rot)
	e.mu.Unlock()
}

func (e *Engine) finish(j *job, rot domain.Rotation) {
	e.mu.Lock()
	j.current = cloneRotation(rot)
	if e.active == j {
		e.active = nil
	}
	close(j.done)
	e.mu.Unlock()
}

func (e *Engine) load(ctx context.Context, id string) (domain.Rotation, error) {
	rot, err := e.store.Get(ctx, id)
	if err != nil {
		return domain.Rotation{}, err
	}
	return cloneRotation(rot), nil
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("rotation: generate id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func cloneIP(ip *domain.IP) *domain.IP {
	if ip == nil {
		return nil
	}
	v := *ip
	return &v
}

func cloneRotation(rot domain.Rotation) domain.Rotation {
	rot.ActiveIPBefore = cloneIP(rot.ActiveIPBefore)
	rot.ActiveIPAfter = cloneIP(rot.ActiveIPAfter)
	if rot.CompletedAt != nil {
		v := *rot.CompletedAt
		rot.CompletedAt = &v
	}
	if rot.Error != nil {
		v := *rot.Error
		rot.Error = &v
	}
	return rot
}
