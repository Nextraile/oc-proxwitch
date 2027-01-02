package rotation

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/egress"
)

type leaseEgress func(ctx context.Context) (egress.Lease, error)

func (f leaseEgress) Acquire(ctx context.Context) (egress.Lease, error) {
	return f(ctx)
}

func testLease(ip string, closes *int32) egress.Lease {
	return egress.Lease{
		IP: ip,
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("not dialed")
		},
		Close: func() error {
			if closes != nil {
				*closes = *closes + 1
			}
			return nil
		},
	}
}

type burnCall struct {
	ip     domain.IP
	reason domain.BurnReason
}

type fakeBurner struct {
	mu    sync.Mutex
	calls []burnCall
	err   error
}

func (b *fakeBurner) Burn(_ context.Context, ip domain.IP, reason domain.BurnReason) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls = append(b.calls, burnCall{ip: ip, reason: reason})
	return b.err
}

func (b *fakeBurner) snapshot() []burnCall {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]burnCall, len(b.calls))
	copy(out, b.calls)
	return out
}

func TestWaitForLeaseStartupReturnsErrNoLease_R18(t *testing.T) {
	engine := mustEngine(t, newMemStore(), mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "203.0.113.1", nil }),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return true }),
		MaxAttempts: 1,
	}), EngineOptions{})

	_, err := engine.WaitForLease(context.Background(), 20*time.Millisecond)
	if !errors.Is(err, ErrNoLease) {
		t.Fatalf("WaitForLease() error = %v, want ErrNoLease", err)
	}
}

func TestWaitForLeaseWaitsForRotationInProgress_R17(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var releaseOnce sync.Once
	releaseNow := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseNow()

	var closes int32
	searcher := mustSearcher(t, SearchOptions{
		Egress: leaseEgress(func(ctx context.Context) (egress.Lease, error) {
			startOnce.Do(func() { close(started) })
			select {
			case <-release:
				return testLease("203.0.113.10", &closes), nil
			case <-ctx.Done():
				return egress.Lease{}, ctx.Err()
			}
		}),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 2,
	})
	engine := mustEngine(t, newMemStore(), searcher, EngineOptions{})
	rot, err := engine.Trigger(context.Background(), domain.TriggerReactive)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	waitForClosed(t, started)

	type result struct {
		lease egress.Lease
		err   error
	}
	resultCh := make(chan result, 1)
	go func() {
		lease, err := engine.WaitForLease(context.Background(), time.Second)
		resultCh <- result{lease: lease, err: err}
	}()

	select {
	case got := <-resultCh:
		t.Fatalf("WaitForLease() returned before rotation completed: %+v", got)
	case <-time.After(20 * time.Millisecond):
	}

	releaseNow()
	got := <-resultCh
	if got.err != nil {
		t.Fatalf("WaitForLease() error = %v", got.err)
	}
	if got.lease.IP != "203.0.113.10" || got.lease.DialContext == nil {
		t.Fatalf("WaitForLease() lease = %+v, want IP 203.0.113.10 with DialContext", got.lease)
	}
	if _, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second); err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if closes != 0 {
		t.Fatalf("active lease closes = %d, want 0", closes)
	}
}

func TestWaitForLeaseTimesOutWhileRotationInProgress_R17(t *testing.T) {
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
	engine := mustEngine(t, newMemStore(), searcher, EngineOptions{})
	rot, err := engine.Trigger(context.Background(), domain.TriggerReactive)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	waitForClosed(t, started)

	if _, err := engine.WaitForLease(context.Background(), 20*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("WaitForLease() error = %v, want context.DeadlineExceeded", err)
	}
	releaseNow()
	if _, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second); err != nil {
		t.Fatalf("WaitForCompletion() after release error = %v", err)
	}
}

func TestWaitForLeaseAfterFailedRotationReturnsErrNoLease(t *testing.T) {
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "", errors.New("egress failed") }),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return true }),
		MaxAttempts: 1,
	})
	engine := mustEngine(t, newMemStore(), searcher, EngineOptions{})
	rot, err := engine.Trigger(context.Background(), domain.TriggerReactive)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	if _, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second); err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if _, err := engine.WaitForLease(context.Background(), 20*time.Millisecond); !errors.Is(err, ErrNoLease) {
		t.Fatalf("WaitForLease() error = %v, want ErrNoLease", err)
	}
}

func TestBurnAndRotateAsyncBurnsSyncAndRotates(t *testing.T) {
	store := newMemStore()
	var oldCloses int32
	initialIP := domain.IP("203.0.113.1")
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseFirst) }) }
	defer release()

	calls := 0
	searcher := mustSearcher(t, SearchOptions{
		Egress: leaseEgress(func(ctx context.Context) (egress.Lease, error) {
			calls++
			if calls == 1 {
				close(firstStarted)
				select {
				case <-releaseFirst:
					return testLease("203.0.113.1", &oldCloses), nil
				case <-ctx.Done():
					return egress.Lease{}, ctx.Err()
				}
			}
			return testLease("203.0.113.2", new(int32)), nil
		}),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 2,
	})
	burner := &fakeBurner{}
	engine := mustEngine(t, store, searcher, EngineOptions{Burner: burner})
	// Establish an active lease first.
	initial, err := engine.Trigger(context.Background(), domain.TriggerManual)
	if err != nil {
		t.Fatalf("initial Trigger() error = %v", err)
	}
	waitForClosed(t, firstStarted)
	release()
	if _, err := engine.WaitForCompletion(context.Background(), initial.ID, time.Second); err != nil {
		t.Fatalf("initial WaitForCompletion() error = %v", err)
	}
	if got := engine.ActiveIP(); got == nil || *got != initialIP {
		t.Fatalf("ActiveIP() = %v, want %s", got, initialIP)
	}

	if err := engine.BurnAndRotateAsync(context.Background(), string(initialIP), domain.BurnReasonQuotaExceeded); err != nil {
		t.Fatalf("BurnAndRotateAsync() error = %v", err)
	}
	burned := burner.snapshot()
	if len(burned) != 1 || burned[0].ip != initialIP || burned[0].reason != domain.BurnReasonQuotaExceeded {
		t.Fatalf("burn calls = %+v, want quota_exceeded for %s", burned, initialIP)
	}
	lease, err := engine.WaitForLease(context.Background(), time.Second)
	if err != nil {
		t.Fatalf("WaitForLease() error = %v", err)
	}
	if lease.IP != "203.0.113.2" {
		t.Fatalf("WaitForLease() ip = %q, want 203.0.113.2", lease.IP)
	}
	if oldCloses != 1 {
		t.Fatalf("old lease closes = %d, want 1", oldCloses)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.rotations) != 2 {
		t.Fatalf("stored rotations = %d, want 2", len(store.rotations))
	}
}

func TestBurnAndRotateAsyncConcurrentCallsSingleRotation(t *testing.T) {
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
				return "203.0.113.30", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 2,
	})
	burner := &fakeBurner{}
	engine := mustEngine(t, store, searcher, EngineOptions{Burner: burner})

	const callers = 5
	var wg sync.WaitGroup
	errs := make([]error, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs[idx] = engine.BurnAndRotateAsync(context.Background(), "203.0.113.29", domain.BurnReasonQuotaExceeded)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("BurnAndRotateAsync() caller %d error = %v", i, err)
		}
	}
	waitForClosed(t, started)
	releaseNow()
	if _, err := engine.WaitForLease(context.Background(), time.Second); err != nil {
		t.Fatalf("WaitForLease() error = %v", err)
	}
	if got := len(burner.snapshot()); got != callers {
		t.Fatalf("burn calls = %d, want %d", got, callers)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.rotations) != 1 {
		t.Fatalf("stored rotations = %d, want 1", len(store.rotations))
	}
}

func TestBurnAndRotateAsyncBurnErrorDoesNotRotate(t *testing.T) {
	burnErr := errors.New("burn failed")
	burner := &fakeBurner{err: burnErr}
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "203.0.113.40", nil }),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return true }),
		MaxAttempts: 1,
	})
	engine := mustEngine(t, newMemStore(), searcher, EngineOptions{Burner: burner})
	if err := engine.BurnAndRotateAsync(context.Background(), "203.0.113.1", domain.BurnReasonTimeout); !errors.Is(err, burnErr) {
		t.Fatalf("BurnAndRotateAsync() error = %v, want burn error", err)
	}
	if engine.CurrentRotationID() != "" {
		t.Fatalf("CurrentRotationID() = %q, want empty after failed burn", engine.CurrentRotationID())
	}
}

func TestBurnAndRotateAsyncRequiresBurner(t *testing.T) {
	searcher := mustSearcher(t, SearchOptions{
		Egress:      egressFunc(func(context.Context) (string, error) { return "203.0.113.1", nil }),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return true }),
		MaxAttempts: 1,
	})
	engine := mustEngine(t, newMemStore(), searcher, EngineOptions{})
	if err := engine.BurnAndRotateAsync(context.Background(), "203.0.113.1", domain.BurnReasonQuotaExceeded); err == nil {
		t.Fatal("BurnAndRotateAsync() error = nil, want burner required error")
	}
}

func TestSearcherClosesRejectedLeases_R2(t *testing.T) {
	var attempts int
	closes := make([]int32, 3)
	var validClose int32
	searcher := mustSearcher(t, SearchOptions{
		Egress: leaseEgress(func(context.Context) (egress.Lease, error) {
			idx := attempts
			attempts++
			switch idx {
			case 0:
				return testLease("203.0.113.1", &closes[0]), nil
			case 1:
				return testLease("203.0.113.2", &closes[1]), nil
			default:
				return testLease("203.0.113.3", &validClose), nil
			}
		}),
		Pool: poolFunc(func(candidate, activeIP domain.IP) bool {
			return candidate != activeIP && candidate != "203.0.113.2"
		}),
		MaxAttempts: 3,
	})

	lease, attemptsUsed, err := searcher.Search(context.Background(), "203.0.113.1")
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if lease.IP != "203.0.113.3" || attemptsUsed != 3 {
		t.Fatalf("Search() = lease %+v attempts %d, want 203.0.113.3 attempts 3", lease, attemptsUsed)
	}
	if closes[0] != 1 || closes[1] != 1 {
		t.Fatalf("rejected lease closes = %v, want unchanged and burned both closed once", closes[:2])
	}
	if validClose != 0 {
		t.Fatalf("valid lease closes = %d, want 0 before active", validClose)
	}
}

func TestLeaseStatusSnapshot_A5(t *testing.T) {
	clock := newFakeClock()
	t0 := clock.Now()
	active := domain.IP("203.0.113.1")
	var mu sync.Mutex
	calls := 0
	secondStarted := make(chan struct{})
	release := make(chan struct{})
	searcher := mustSearcher(t, SearchOptions{
		Egress: leaseEgress(func(ctx context.Context) (egress.Lease, error) {
			mu.Lock()
			call := calls
			calls++
			mu.Unlock()
			if call == 0 {
				lease := testLease("203.0.113.2", nil)
				lease.Source = "warp"
				lease.TraceChecked = true
				lease.TraceVerified = true
				return lease, nil
			}
			close(secondStarted)
			select {
			case <-release:
				return testLease("203.0.113.3", nil), nil
			case <-ctx.Done():
				return egress.Lease{}, ctx.Err()
			}
		}),
		Pool:        poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
		MaxAttempts: 1,
	})
	engine := mustEngine(t, newMemStore(), searcher, EngineOptions{
		ActiveIP: &active,
		Burner:   &fakeBurner{},
		Now:      clock.Now,
	})

	startup := engine.LeaseStatus()
	if !startup.HasLease || startup.IP != "203.0.113.1" || startup.HasDialer ||
		startup.Source != "" || !startup.AcquiredAt.Equal(t0) {
		t.Fatalf("startup LeaseStatus() = %+v, want active 203.0.113.1 acquired at %v", startup, t0)
	}

	clock.Advance(10 * time.Second)
	rot, err := engine.Trigger(context.Background(), domain.TriggerReactive)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	completed, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusSucceeded {
		t.Fatalf("rotation status = %q, want succeeded", completed.Status)
	}
	snap := engine.LeaseStatus()
	if !snap.HasLease || snap.IP != "203.0.113.2" || snap.Source != "warp" || !snap.HasDialer ||
		!snap.TraceChecked || !snap.TraceVerified || !snap.AcquiredAt.Equal(t0.Add(10*time.Second)) {
		t.Fatalf("LeaseStatus() after success = %+v, want active 203.0.113.2 with dialer/trace/acquired-at", snap)
	}

	if err := engine.BurnAndRotateAsync(context.Background(), "203.0.113.2", domain.BurnReasonQuotaExceeded); err != nil {
		t.Fatalf("BurnAndRotateAsync() error = %v", err)
	}
	select {
	case <-secondStarted:
	case <-time.After(time.Second):
		t.Fatal("replacement search did not start")
	}
	cleared := engine.LeaseStatus()
	if cleared.HasLease || cleared.IP != "" || !cleared.AcquiredAt.IsZero() || cleared.HasDialer {
		t.Fatalf("LeaseStatus() after burn = %+v, want cleared lease", cleared)
	}
	close(release)
	lease, err := engine.WaitForLease(context.Background(), time.Second)
	if err != nil {
		t.Fatalf("WaitForLease() after burn error = %v", err)
	}
	if lease.IP != "203.0.113.3" {
		t.Fatalf("WaitForLease() ip = %q, want 203.0.113.3", lease.IP)
	}
}
