package rotation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/observability"
)

type memStore struct {
	mu        sync.Mutex
	rotations map[string]domain.Rotation
}

func newMemStore() *memStore {
	return &memStore{rotations: make(map[string]domain.Rotation)}
}

func (s *memStore) Insert(_ context.Context, rot domain.Rotation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.rotations[rot.ID]; exists {
		return fmt.Errorf("duplicate rotation %q", rot.ID)
	}
	s.rotations[rot.ID] = cloneRotation(rot)
	return nil
}

func (s *memStore) Update(_ context.Context, rot domain.Rotation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.rotations[rot.ID]; !exists {
		return domain.ErrRotationNotFound
	}
	s.rotations[rot.ID] = cloneRotation(rot)
	return nil
}

func (s *memStore) Get(_ context.Context, id string) (domain.Rotation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rot, exists := s.rotations[id]
	if !exists {
		return domain.Rotation{}, domain.ErrRotationNotFound
	}
	return cloneRotation(rot), nil
}

func mustSearcher(t *testing.T, opts SearchOptions) *Searcher {
	t.Helper()
	searcher, err := NewSearcher(opts)
	if err != nil {
		t.Fatalf("NewSearcher() error = %v", err)
	}
	return searcher
}

func mustEngine(t *testing.T, store Store, search *Searcher, opts EngineOptions) *Engine {
	t.Helper()
	engine, err := NewEngine(store, search, opts)
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	return engine
}

func waitForClosed(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for signal")
	}
}

func TestEngineConcurrentTrigger_R4(t *testing.T) {
	store := newMemStore()
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var releaseOnce sync.Once
	releaseNow := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseNow()

	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(ctx context.Context) (string, error) {
			startOnce.Do(func() { close(started) })
			select {
			case <-release:
				return "203.0.113.10", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 2,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{})
	ctx := context.Background()

	first, err := engine.Trigger(ctx, domain.TriggerReactive)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	waitForClosed(t, started)

	second, err := engine.Trigger(ctx, domain.TriggerManual)
	if !errors.Is(err, domain.ErrRotationInProgress) {
		t.Fatalf("concurrent Trigger() error = %v, want ErrRotationInProgress", err)
	}
	if second.ID != first.ID {
		t.Fatalf("concurrent Trigger() rotation ID = %q, want active %q", second.ID, first.ID)
	}

	releaseNow()
	completed, err := engine.WaitForCompletion(ctx, first.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusSucceeded {
		t.Fatalf("WaitForCompletion() status = %q, want succeeded", completed.Status)
	}
}

func TestEngineRetriesInvalidCandidates_R13(t *testing.T) {
	store := newMemStore()
	active := domain.IP("203.0.113.1")
	sequence := []string{"203.0.113.1", "203.0.113.2", "203.0.113.3"}
	calls := 0
	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(context.Context) (string, error) {
			if calls >= len(sequence) {
				return "", errors.New("unexpected extra call")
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
	engine := mustEngine(t, store, searcher, EngineOptions{ActiveIP: &active})

	rot, err := engine.Trigger(context.Background(), domain.TriggerReactive)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	completed, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusSucceeded {
		t.Fatalf("Status = %q, want succeeded", completed.Status)
	}
	if completed.Attempts != 3 {
		t.Fatalf("Attempts = %d, want 3", completed.Attempts)
	}
	if completed.ActiveIPBefore == nil || *completed.ActiveIPBefore != "203.0.113.1" {
		t.Fatalf("ActiveIPBefore = %v, want 203.0.113.1", completed.ActiveIPBefore)
	}
	if completed.ActiveIPAfter == nil || *completed.ActiveIPAfter != "203.0.113.3" {
		t.Fatalf("ActiveIPAfter = %v, want 203.0.113.3", completed.ActiveIPAfter)
	}
	if completed.CompletedAt == nil {
		t.Fatal("CompletedAt = nil, want timestamp")
	}

	persisted, err := store.Get(context.Background(), rot.ID)
	if err != nil {
		t.Fatalf("store.Get() error = %v", err)
	}
	if persisted.Status != completed.Status || persisted.Attempts != completed.Attempts {
		t.Fatalf("persisted rotation = %+v, want %+v", persisted, completed)
	}
}

func TestEngineUsesNewActiveIPForNextRotation(t *testing.T) {
	store := newMemStore()
	sequence := []string{"203.0.113.10", "203.0.113.10", "203.0.113.11"}
	calls := 0
	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(context.Context) (string, error) {
			if calls >= len(sequence) {
				return "", errors.New("unexpected extra call")
			}
			ip := sequence[calls]
			calls++
			return ip, nil
		}),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 3,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{})
	first, err := engine.Trigger(context.Background(), domain.TriggerManual)
	if err != nil {
		t.Fatalf("first Trigger() error = %v", err)
	}
	if _, err := engine.WaitForCompletion(context.Background(), first.ID, time.Second); err != nil {
		t.Fatalf("first WaitForCompletion() error = %v", err)
	}

	second, err := engine.Trigger(context.Background(), domain.TriggerManual)
	if err != nil {
		t.Fatalf("second Trigger() error = %v", err)
	}
	completed, err := engine.WaitForCompletion(context.Background(), second.ID, time.Second)
	if err != nil {
		t.Fatalf("second WaitForCompletion() error = %v", err)
	}
	if completed.Attempts != 2 {
		t.Fatalf("second Attempts = %d, want 2", completed.Attempts)
	}
	if completed.ActiveIPAfter == nil || *completed.ActiveIPAfter != "203.0.113.11" {
		t.Fatalf("second ActiveIPAfter = %v, want 203.0.113.11", completed.ActiveIPAfter)
	}
}

func TestEngineWaitForCompletionTimeout_R17(t *testing.T) {
	store := newMemStore()
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var releaseOnce sync.Once
	releaseNow := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseNow()

	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(ctx context.Context) (string, error) {
			startOnce.Do(func() { close(started) })
			select {
			case <-release:
				return "203.0.113.20", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 2,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{})
	ctx := context.Background()

	rot, err := engine.Trigger(ctx, domain.TriggerReactive)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	waitForClosed(t, started)

	timedOut, err := engine.WaitForCompletion(ctx, rot.ID, 20*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("WaitForCompletion() error = %v, want context.DeadlineExceeded", err)
	}
	if timedOut.ID != rot.ID || timedOut.Status != domain.RotationStatusSearching {
		t.Fatalf("timed-out rotation = %+v, want searching %q", timedOut, rot.ID)
	}

	releaseNow()
	completed, err := engine.WaitForCompletion(ctx, rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() after release error = %v", err)
	}
	if completed.Status != domain.RotationStatusSucceeded {
		t.Fatalf("Status after release = %q, want succeeded", completed.Status)
	}
}

func TestEngineWaitForCompletionMissing_R17(t *testing.T) {
	store := newMemStore()
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "203.0.113.1", nil }),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 1,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{})

	_, err := engine.WaitForCompletion(context.Background(), "missing-id", time.Second)
	if !errors.Is(err, domain.ErrRotationNotFound) {
		t.Fatalf("WaitForCompletion() error = %v, want ErrRotationNotFound", err)
	}
}

func TestEngineMaxAttemptsFailure_R13(t *testing.T) {
	store := newMemStore()
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "203.0.113.1", nil }),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return false }),
		MaxAttempts: 3,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{})

	rot, err := engine.Trigger(context.Background(), domain.TriggerReactive)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	completed, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusFailed {
		t.Fatalf("Status = %q, want failed", completed.Status)
	}
	if completed.Attempts != 3 {
		t.Fatalf("Attempts = %d, want 3", completed.Attempts)
	}
	if completed.Error == nil || completed.Error.Code != domain.RotationErrorMaxAttemptsExhausted {
		t.Fatalf("Error = %+v, want max_attempts_exhausted", completed.Error)
	}
}

func TestEngineEgressFailureRecordsCode(t *testing.T) {
	store := newMemStore()
	sourceErr := errors.New("warp rotate failed")
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "", sourceErr }),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return true }),
		MaxAttempts: 3,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{})

	rot, err := engine.Trigger(context.Background(), domain.TriggerManual)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	completed, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusFailed {
		t.Fatalf("Status = %q, want failed", completed.Status)
	}
	if completed.Attempts != 1 {
		t.Fatalf("Attempts = %d, want 1", completed.Attempts)
	}
	if completed.Error == nil || completed.Error.Code != domain.RotationErrorEgressSourceFailed {
		t.Fatalf("Error = %+v, want egress_source_failed", completed.Error)
	}
	if !strings.Contains(completed.Error.Message, "warp rotate failed") {
		t.Fatalf("Error message = %q, want source error", completed.Error.Message)
	}
}

func TestEngineInvalidTrigger(t *testing.T) {
	store := newMemStore()
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "203.0.113.1", nil }),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return true }),
		MaxAttempts: 1,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{})

	_, err := engine.Trigger(context.Background(), domain.Trigger("periodic"))
	if !errors.Is(err, domain.ErrInvalidTrigger) {
		t.Fatalf("Trigger() error = %v, want ErrInvalidTrigger", err)
	}
}

func TestStartupRotation_R18(t *testing.T) {
	store := newMemStore()
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var releaseOnce sync.Once
	releaseNow := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseNow()

	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(ctx context.Context) (string, error) {
			startOnce.Do(func() { close(started) })
			select {
			case <-release:
				return "203.0.113.40", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 2,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{})
	ctx := context.Background()

	rot, err := engine.Trigger(ctx, domain.TriggerReactive)
	if err != nil {
		t.Fatalf("startup Trigger() error = %v", err)
	}
	if rot.Trigger != domain.TriggerReactive {
		t.Fatalf("startup rotation trigger = %q, want reactive", rot.Trigger)
	}
	waitForClosed(t, started)
	if engine.ActiveIP() != nil {
		t.Fatalf("ActiveIP = %v before rotation completion, want nil", *engine.ActiveIP())
	}

	releaseNow()
	lease, err := engine.WaitForLease(ctx, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("WaitForLease() error = %v", err)
	}
	if lease.IP != "203.0.113.40" {
		t.Fatalf("WaitForLease() IP = %q, want 203.0.113.40", lease.IP)
	}
	completed, err := engine.WaitForCompletion(ctx, rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusSucceeded {
		t.Fatalf("rotation status = %q, want succeeded", completed.Status)
	}
	store.mu.Lock()
	rotationCount := len(store.rotations)
	store.mu.Unlock()
	if rotationCount != 1 {
		t.Fatalf("rotation count = %d, want 1 startup rotation without manual trigger", rotationCount)
	}
}

func TestStartupWaitForLeaseBeforeReady_R17(t *testing.T) {
	newBlockingStartup := func(t *testing.T) (*Engine, *memStore, domain.Rotation, chan struct{}, func()) {
		t.Helper()
		store := newMemStore()
		started := make(chan struct{})
		release := make(chan struct{})
		var startOnce sync.Once
		var releaseOnce sync.Once
		releaseNow := func() { releaseOnce.Do(func() { close(release) }) }
		searcher := mustSearcher(t, SearchOptions{
			Egress: egressFunc(func(ctx context.Context) (string, error) {
				startOnce.Do(func() { close(started) })
				select {
				case <-release:
					return "203.0.113.41", nil
				case <-ctx.Done():
					return "", ctx.Err()
				}
			}),
			Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
			MaxAttempts: 2,
		})
		engine := mustEngine(t, store, searcher, EngineOptions{})
		rot, err := engine.Trigger(context.Background(), domain.TriggerReactive)
		if err != nil {
			t.Fatalf("startup Trigger() error = %v", err)
		}
		if rot.Trigger != domain.TriggerReactive {
			t.Fatalf("startup rotation trigger = %q, want reactive", rot.Trigger)
		}
		waitForClosed(t, started)
		return engine, store, rot, started, releaseNow
	}

	t.Run("succeeds_after_egress_release", func(t *testing.T) {
		engine, _, rot, _, releaseNow := newBlockingStartup(t)
		defer releaseNow()
		type waitResult struct {
			ip  string
			err error
		}
		resultCh := make(chan waitResult, 1)
		go func() {
			lease, err := engine.WaitForLease(context.Background(), time.Second)
			resultCh <- waitResult{ip: lease.IP, err: err}
		}()
		releaseNow()
		result := <-resultCh
		if result.err != nil {
			t.Fatalf("WaitForLease() error = %v", result.err)
		}
		if result.ip != "203.0.113.41" {
			t.Fatalf("WaitForLease() IP = %q, want 203.0.113.41", result.ip)
		}
		completed, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second)
		if err != nil {
			t.Fatalf("WaitForCompletion() error = %v", err)
		}
		if completed.Status != domain.RotationStatusSucceeded {
			t.Fatalf("rotation status = %q, want succeeded", completed.Status)
		}
	})

	t.Run("deadline_exceeded_before_ready", func(t *testing.T) {
		engine, _, rot, _, releaseNow := newBlockingStartup(t)
		defer releaseNow()
		lease, err := engine.WaitForLease(context.Background(), 20*time.Millisecond)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("WaitForLease() error = %v, want context.DeadlineExceeded", err)
		}
		if lease.IP != "" {
			t.Fatalf("WaitForLease() IP = %q, want empty on timeout", lease.IP)
		}
		if engine.ActiveIP() != nil {
			t.Fatalf("ActiveIP = %v before rotation ready, want nil", *engine.ActiveIP())
		}
		releaseNow()
		completed, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second)
		if err != nil {
			t.Fatalf("WaitForCompletion() error = %v", err)
		}
		if completed.Status != domain.RotationStatusSucceeded {
			t.Fatalf("rotation status = %q, want succeeded after release", completed.Status)
		}
	})
}

func TestStreamSafety_R3(t *testing.T) {
	store := newMemStore()
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "203.0.113.10", nil }),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 2,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{RotationWaitMax: 500 * time.Millisecond})
	engine.StreamStarted()
	if got := engine.ActiveStreams(); got != 1 {
		t.Fatalf("ActiveStreams() = %d, want 1", got)
	}

	type triggerResult struct {
		rot domain.Rotation
		err error
	}
	resultCh := make(chan triggerResult, 1)
	go func() {
		rot, err := engine.Trigger(context.Background(), domain.TriggerManual)
		resultCh <- triggerResult{rot: rot, err: err}
	}()

	select {
	case res := <-resultCh:
		t.Fatalf("Trigger() returned before stream finished: rot=%+v err=%v", res.rot, res.err)
	case <-time.After(50 * time.Millisecond):
	}
	store.mu.Lock()
	inserted := len(store.rotations)
	store.mu.Unlock()
	if inserted != 0 {
		t.Fatalf("rotations inserted while stream active = %d, want 0", inserted)
	}

	engine.StreamFinished()
	if got := engine.ActiveStreams(); got != 0 {
		t.Fatalf("ActiveStreams() = %d, want 0", got)
	}

	var res triggerResult
	select {
	case res = <-resultCh:
	case <-time.After(time.Second):
		t.Fatal("Trigger() did not resume after stream finished")
	}
	if res.err != nil {
		t.Fatalf("Trigger() error = %v", res.err)
	}
	completed, err := engine.WaitForCompletion(context.Background(), res.rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusSucceeded {
		t.Fatalf("rotation status = %q, want succeeded", completed.Status)
	}
}

func TestStreamSafetyTimeout_R3(t *testing.T) {
	store := newMemStore()
	bus := observability.NewEventBus()
	events := bus.Subscribe()
	defer bus.Unsubscribe(events)
	burner := &fakeBurner{}
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "203.0.113.10", nil }),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 2,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{
		Burner:          burner,
		Events:          bus,
		RotationWaitMax: 20 * time.Millisecond,
	})
	engine.StreamStarted()
	defer engine.StreamFinished()

	if _, err := engine.Trigger(context.Background(), domain.TriggerManual); !errors.Is(err, ErrStreamWaitTimeout) {
		t.Fatalf("Trigger() error = %v, want ErrStreamWaitTimeout", err)
	}
	if got := engine.ActiveStreams(); got != 1 {
		t.Fatalf("ActiveStreams() after timeout = %d, want 1", got)
	}
	store.mu.Lock()
	inserted := len(store.rotations)
	store.mu.Unlock()
	if inserted != 0 {
		t.Fatalf("rotations inserted on timeout = %d, want 0", inserted)
	}
	select {
	case event := <-events:
		t.Fatalf("event emitted on timeout = %q, want none", event.Name)
	default:
	}

	if err := engine.BurnAndRotateAsync(context.Background(), "203.0.113.1", domain.BurnReasonQuotaExceeded); !errors.Is(err, ErrStreamWaitTimeout) {
		t.Fatalf("BurnAndRotateAsync() error = %v, want ErrStreamWaitTimeout", err)
	}
	if calls := burner.snapshot(); len(calls) != 0 {
		t.Fatalf("burn calls on timeout = %+v, want none", calls)
	}
	store.mu.Lock()
	inserted = len(store.rotations)
	store.mu.Unlock()
	if inserted != 0 {
		t.Fatalf("rotations inserted on burn timeout = %d, want 0", inserted)
	}
	select {
	case event := <-events:
		t.Fatalf("event emitted on burn timeout = %q, want none", event.Name)
	default:
	}
}

func TestFailureCooldownBlocks_R22(t *testing.T) {
	store := newMemStore()
	clock := newFakeClock()
	burner := &fakeBurner{}
	active := domain.IP("203.0.113.1")
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "203.0.113.20", nil }),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return false }),
		MaxAttempts: 2,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{
		ActiveIP:        &active,
		Burner:          burner,
		Now:             clock.Now,
		FailureCooldown: 300 * time.Second,
	})

	rot, err := engine.Trigger(context.Background(), domain.TriggerReactive)
	if err != nil {
		t.Fatalf("first Trigger() error = %v", err)
	}
	completed, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusFailed || completed.Error == nil ||
		completed.Error.Code != domain.RotationErrorMaxAttemptsExhausted {
		t.Fatalf("failed rotation = %+v, want max_attempts_exhausted", completed)
	}

	if _, err := engine.Trigger(context.Background(), domain.TriggerManual); !errors.Is(err, ErrFailureCooldown) {
		t.Fatalf("Trigger() during cooldown error = %v, want ErrFailureCooldown", err)
	}
	if err := engine.BurnAndRotateAsync(context.Background(), "203.0.113.1", domain.BurnReasonQuotaExceeded); !errors.Is(err, ErrFailureCooldown) {
		t.Fatalf("BurnAndRotateAsync() during cooldown error = %v, want ErrFailureCooldown", err)
	}
	if calls := burner.snapshot(); len(calls) != 0 {
		t.Fatalf("burn calls during cooldown = %+v, want none", calls)
	}
	if activeIP := engine.ActiveIP(); activeIP == nil || *activeIP != active {
		t.Fatalf("ActiveIP() during cooldown = %v, want %s", activeIP, active)
	}
	store.mu.Lock()
	rotationCount := len(store.rotations)
	store.mu.Unlock()
	if rotationCount != 1 {
		t.Fatalf("rotation count during cooldown = %d, want 1", rotationCount)
	}
}

func TestBurnAndRotateChecksCooldownAfterStreamWait_R22(t *testing.T) {
	store := newMemStore()
	burner := &fakeBurner{}
	active := domain.IP("203.0.113.1")
	failureStarted := make(chan struct{})
	releaseFailure := make(chan struct{})
	var startedOnce sync.Once
	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(ctx context.Context) (string, error) {
			startedOnce.Do(func() { close(failureStarted) })
			select {
			case <-releaseFailure:
				return "", errors.New("egress failed")
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return true }),
		MaxAttempts: 1,
	})
	engine := mustEngine(t, store, searcher, EngineOptions{
		ActiveIP:        &active,
		Burner:          burner,
		FailureCooldown: 300 * time.Second,
	})

	rot, err := engine.Trigger(context.Background(), domain.TriggerReactive)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	waitForClosed(t, failureStarted)
	engine.StreamStarted()
	burnResult := make(chan error, 1)
	go func() {
		burnResult <- engine.BurnAndRotateAsync(context.Background(), "203.0.113.1", domain.BurnReasonQuotaExceeded)
	}()
	time.Sleep(50 * time.Millisecond)

	close(releaseFailure)
	completed, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusFailed {
		t.Fatalf("rotation status = %q, want failed", completed.Status)
	}
	engine.StreamFinished()

	select {
	case err := <-burnResult:
		if !errors.Is(err, ErrFailureCooldown) {
			t.Fatalf("BurnAndRotateAsync() error = %v, want ErrFailureCooldown", err)
		}
	case <-time.After(time.Second):
		t.Fatal("BurnAndRotateAsync() did not return after stream finished")
	}
	if calls := burner.snapshot(); len(calls) != 0 {
		t.Fatalf("burn calls during cooldown after wait = %+v, want none", calls)
	}
	if activeIP := engine.ActiveIP(); activeIP == nil || *activeIP != active {
		t.Fatalf("ActiveIP() after blocked burn = %v, want %s", activeIP, active)
	}
}

func TestFailureCooldownEgressFailure_R22(t *testing.T) {
	clock := newFakeClock()
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "", errors.New("warp rotate failed") }),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return true }),
		MaxAttempts: 2,
	})
	engine := mustEngine(t, newMemStore(), searcher, EngineOptions{
		Now:             clock.Now,
		FailureCooldown: 300 * time.Second,
	})
	rot, err := engine.Trigger(context.Background(), domain.TriggerReactive)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	completed, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusFailed || completed.Error == nil ||
		completed.Error.Code != domain.RotationErrorEgressSourceFailed {
		t.Fatalf("failed rotation = %+v, want egress_source_failed", completed)
	}
	if _, err := engine.Trigger(context.Background(), domain.TriggerManual); !errors.Is(err, ErrFailureCooldown) {
		t.Fatalf("Trigger() after egress failure error = %v, want ErrFailureCooldown", err)
	}
}

func TestFailureCooldownExpires_R22(t *testing.T) {
	clock := newFakeClock()
	succeed := false
	active := domain.IP("203.0.113.1")
	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(context.Context) (string, error) { return "203.0.113.10", nil }),
		Pool: poolFunc(func(candidate, activeIP domain.IP) bool {
			return succeed && candidate != activeIP
		}),
		MaxAttempts: 2,
		Now:         clock.Now,
	})
	engine := mustEngine(t, newMemStore(), searcher, EngineOptions{
		ActiveIP:        &active,
		Now:             clock.Now,
		FailureCooldown: 300 * time.Second,
	})

	first, err := engine.Trigger(context.Background(), domain.TriggerReactive)
	if err != nil {
		t.Fatalf("first Trigger() error = %v", err)
	}
	if completed, err := engine.WaitForCompletion(context.Background(), first.ID, time.Second); err != nil || completed.Status != domain.RotationStatusFailed {
		t.Fatalf("first rotation = %+v, err=%v, want failed", completed, err)
	}

	clock.Advance(299 * time.Second)
	if _, err := engine.Trigger(context.Background(), domain.TriggerManual); !errors.Is(err, ErrFailureCooldown) {
		t.Fatalf("Trigger() before expiry error = %v, want ErrFailureCooldown", err)
	}

	clock.Advance(time.Second)
	succeed = true
	second, err := engine.Trigger(context.Background(), domain.TriggerManual)
	if err != nil {
		t.Fatalf("Trigger() at expiry error = %v", err)
	}
	completed, err := engine.WaitForCompletion(context.Background(), second.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() at expiry error = %v", err)
	}
	if completed.Status != domain.RotationStatusSucceeded {
		t.Fatalf("second rotation status = %q, want succeeded", completed.Status)
	}
}
