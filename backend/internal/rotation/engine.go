package rotation

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/observability"
)

const DefaultRotationWaitMax = 15 * time.Second

// Store persists rotation jobs.
type Store interface {
	Insert(ctx context.Context, rot domain.Rotation) error
	Update(ctx context.Context, rot domain.Rotation) error
	Get(ctx context.Context, id string) (domain.Rotation, error)
}

// EngineOptions configures an Engine.
type EngineOptions struct {
	ActiveIP *domain.IP
	Now      func() time.Time
	Events   observability.EventBus
}

// Engine serializes rotation jobs (R4) and exposes bounded waiting (R17).
type Engine struct {
	store  Store
	search *Searcher
	now    func() time.Time
	events observability.EventBus

	mu       sync.Mutex
	active   *job
	activeIP *domain.IP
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
	return &Engine{
		store:    store,
		search:   search,
		now:      now,
		events:   opts.Events,
		activeIP: cloneIP(opts.ActiveIP),
	}, nil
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
	if !opts.Trigger.Valid() {
		return domain.Rotation{}, domain.ErrInvalidTrigger
	}
	if utf8.RuneCountInString(opts.Note) > 500 {
		return domain.Rotation{}, domain.ErrNoteTooLong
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
		ActiveIPBefore: cloneIP(e.activeIP),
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
	return cloneIP(e.activeIP)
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
	activeBefore := cloneIP(e.activeIP)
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
		rot.Status = domain.RotationStatusSucceeded
		rot.ActiveIPAfter = cloneIP(&candidate)
		if err := e.store.Update(ctx, rot); err == nil {
			e.mu.Lock()
			e.activeIP = cloneIP(&candidate)
			e.mu.Unlock()
		}
		e.publish(observability.NewRotationSucceededEvent(rot.ID, string(candidate), attempts))
		e.publish(observability.NewIPActivatedEvent(string(candidate)))
	} else {
		code := domain.RotationErrorEgressSourceFailed
		if errors.Is(searchErr, domain.ErrNoValidCandidate) {
			code = domain.RotationErrorMaxAttemptsExhausted
		}
		rot.Status = domain.RotationStatusFailed
		rot.Error = &domain.RotationError{Code: code, Message: searchErr.Error()}
		_ = e.store.Update(ctx, rot)
		reason := searchErr.Error()
		if reason == "" {
			reason = string(code)
		}
		e.publish(observability.NewRotationFailedEvent(rot.ID, attempts, reason))
	}

	e.finish(j, rot)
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
