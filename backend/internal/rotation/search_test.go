package rotation

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/egress"
)

type egressFunc func(ctx context.Context) (string, error)

func (f egressFunc) Acquire(ctx context.Context) (egress.Lease, error) {
	ip, err := f(ctx)
	if err != nil {
		return egress.Lease{}, err
	}
	return egress.Lease{IP: ip, Close: func() error { return nil }}, nil
}

type poolFunc func(candidate, activeIP domain.IP) bool

func (f poolFunc) IsEligible(candidate, activeIP domain.IP) bool {
	return f(candidate, activeIP)
}

type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	c.sleeps = append(c.sleeps, d)
	c.now = c.now.Add(d)
	c.mu.Unlock()
	return nil
}

func (c *fakeClock) Sleeps() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.sleeps...)
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func TestSearcherRetriesInvalidCandidates_R13(t *testing.T) {
	sequence := []string{"203.0.113.1", "203.0.113.2", "203.0.113.3"}
	calls := 0
	egress := egressFunc(func(context.Context) (string, error) {
		if calls >= len(sequence) {
			return "", errors.New("unexpected extra call")
		}
		ip := sequence[calls]
		calls++
		return ip, nil
	})
	pool := poolFunc(func(candidate, activeIP domain.IP) bool {
		return candidate != activeIP && candidate != "203.0.113.2"
	})
	searcher, err := NewSearcher(SearchOptions{
		Egress:      egress,
		Pool:        pool,
		MaxAttempts: 5,
	})
	if err != nil {
		t.Fatalf("NewSearcher() error = %v", err)
	}

	candidate, attempts, err := searcher.Search(context.Background(), "203.0.113.1")
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if candidate.IP != "203.0.113.3" {
		t.Fatalf("Search() candidate = %q, want 203.0.113.3", candidate.IP)
	}
	if attempts != 3 {
		t.Fatalf("Search() attempts = %d, want 3", attempts)
	}
	if calls != 3 {
		t.Fatalf("egress calls = %d, want 3", calls)
	}
}

func TestSearcherMaxAttempts_R13(t *testing.T) {
	calls := 0
	egress := egressFunc(func(context.Context) (string, error) {
		calls++
		return "203.0.113.1", nil
	})
	pool := poolFunc(func(domain.IP, domain.IP) bool { return false })
	searcher, err := NewSearcher(SearchOptions{
		Egress:      egress,
		Pool:        pool,
		MaxAttempts: 3,
	})
	if err != nil {
		t.Fatalf("NewSearcher() error = %v", err)
	}

	_, attempts, err := searcher.Search(context.Background(), "203.0.113.1")
	if !errors.Is(err, domain.ErrNoValidCandidate) {
		t.Fatalf("Search() error = %v, want ErrNoValidCandidate", err)
	}
	if attempts != 3 {
		t.Fatalf("Search() attempts = %d, want 3", attempts)
	}
	if calls != 3 {
		t.Fatalf("egress calls = %d, want 3", calls)
	}
}

func TestSearcherMinInterval_R12(t *testing.T) {
	clock := newFakeClock()
	var obtained []time.Time
	calls := 0
	egress := egressFunc(func(context.Context) (string, error) {
		obtained = append(obtained, clock.Now())
		calls++
		if calls < 3 {
			return fmt.Sprintf("invalid-%d", calls), nil
		}
		return "valid", nil
	})
	pool := poolFunc(func(candidate, _ domain.IP) bool {
		return candidate == "valid"
	})
	searcher, err := NewSearcher(SearchOptions{
		Egress:      egress,
		Pool:        pool,
		MaxAttempts: 3,
		MinInterval: 3 * time.Second,
		Now:         clock.Now,
		Sleep:       clock.Sleep,
	})
	if err != nil {
		t.Fatalf("NewSearcher() error = %v", err)
	}

	_, attempts, err := searcher.Search(context.Background(), "")
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if attempts != 3 || len(obtained) != 3 {
		t.Fatalf("attempts = %d, obtained = %d, want 3 and 3", attempts, len(obtained))
	}
	if delta := obtained[1].Sub(obtained[0]); delta != 3*time.Second {
		t.Fatalf("interval 1 = %v, want 3s", delta)
	}
	if delta := obtained[2].Sub(obtained[1]); delta != 3*time.Second {
		t.Fatalf("interval 2 = %v, want 3s", delta)
	}
	sleeps := clock.Sleeps()
	if len(sleeps) != 2 || sleeps[0] != 3*time.Second || sleeps[1] != 3*time.Second {
		t.Fatalf("sleeps = %v, want [3s 3s]", sleeps)
	}
}

func TestSearcherMinIntervalAcrossSearches_R12(t *testing.T) {
	clock := newFakeClock()
	var obtained []time.Time
	calls := 0
	egress := egressFunc(func(context.Context) (string, error) {
		obtained = append(obtained, clock.Now())
		calls++
		return fmt.Sprintf("candidate-%d", calls), nil
	})
	pool := poolFunc(func(candidate, _ domain.IP) bool {
		return candidate == "candidate-2"
	})
	searcher, err := NewSearcher(SearchOptions{
		Egress:      egress,
		Pool:        pool,
		MaxAttempts: 1,
		MinInterval: 3 * time.Second,
		Now:         clock.Now,
		Sleep:       clock.Sleep,
	})
	if err != nil {
		t.Fatalf("NewSearcher() error = %v", err)
	}

	if _, _, err := searcher.Search(context.Background(), ""); !errors.Is(err, domain.ErrNoValidCandidate) {
		t.Fatalf("first Search() error = %v, want ErrNoValidCandidate", err)
	}
	candidate, _, err := searcher.Search(context.Background(), "")
	if err != nil {
		t.Fatalf("second Search() error = %v", err)
	}
	if candidate.IP != "candidate-2" {
		t.Fatalf("second Search() candidate = %q, want candidate-2", candidate.IP)
	}
	if len(obtained) != 2 {
		t.Fatalf("obtained = %d, want 2", len(obtained))
	}
	if delta := obtained[1].Sub(obtained[0]); delta != 3*time.Second {
		t.Fatalf("interval across searches = %v, want 3s", delta)
	}
	sleeps := clock.Sleeps()
	if len(sleeps) != 1 || sleeps[0] != 3*time.Second {
		t.Fatalf("sleeps = %v, want [3s]", sleeps)
	}
}

func TestSearcherRetriesRetryableEgressError_R13(t *testing.T) {
	clock := newFakeClock()
	calls := 0
	source := egressFunc(func(context.Context) (string, error) {
		calls++
		if calls <= 2 {
			return "", &egress.RetryableError{
				Err:   fmt.Errorf("%w: rotate cooldown", egress.ErrCooldown),
				After: 15 * time.Second,
			}
		}
		return "203.0.113.10", nil
	})
	pool := poolFunc(func(candidate, activeIP domain.IP) bool {
		return candidate != activeIP
	})
	searcher, err := NewSearcher(SearchOptions{
		Egress:      source,
		Pool:        pool,
		MaxAttempts: 3,
		MinInterval: 3 * time.Second,
		Now:         clock.Now,
		Sleep:       clock.Sleep,
	})
	if err != nil {
		t.Fatalf("NewSearcher() error = %v", err)
	}

	candidate, attempts, err := searcher.Search(context.Background(), "203.0.113.1")
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if candidate.IP != "203.0.113.10" {
		t.Fatalf("Search() candidate = %q, want 203.0.113.10", candidate.IP)
	}
	if attempts != 3 || calls != 3 {
		t.Fatalf("attempts = %d, calls = %d, want 3 and 3", attempts, calls)
	}
	sleeps := clock.Sleeps()
	if len(sleeps) != 2 || sleeps[0] != 15*time.Second || sleeps[1] != 15*time.Second {
		t.Fatalf("sleeps = %v, want [15s 15s]", sleeps)
	}
}

func TestSearcherRetryableErrorBound_R13(t *testing.T) {
	clock := newFakeClock()
	calls := 0
	source := egressFunc(func(context.Context) (string, error) {
		calls++
		return "", &egress.RetryableError{
			Err:   fmt.Errorf("%w: rotate cooldown", egress.ErrCooldown),
			After: 15 * time.Second,
		}
	})
	searcher, err := NewSearcher(SearchOptions{
		Egress:      source,
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return true }),
		MaxAttempts: 2,
		Now:         clock.Now,
		Sleep:       clock.Sleep,
	})
	if err != nil {
		t.Fatalf("NewSearcher() error = %v", err)
	}

	_, attempts, err := searcher.Search(context.Background(), "")
	if !errors.Is(err, domain.ErrNoValidCandidate) {
		t.Fatalf("Search() error = %v, want ErrNoValidCandidate", err)
	}
	if !errors.Is(err, egress.ErrCooldown) {
		t.Fatalf("Search() error = %v, want wrapped ErrCooldown", err)
	}
	if attempts != 2 || calls != 2 {
		t.Fatalf("attempts = %d, calls = %d, want 2 and 2", attempts, calls)
	}
}

func TestSearcherEgressFailure(t *testing.T) {
	sourceErr := errors.New("warp rotate failed")
	calls := 0
	searcher, err := NewSearcher(SearchOptions{
		Egress: egressFunc(func(context.Context) (string, error) {
			calls++
			return "", sourceErr
		}),
		Pool:        poolFunc(func(domain.IP, domain.IP) bool { return true }),
		MaxAttempts: 5,
	})
	if err != nil {
		t.Fatalf("NewSearcher() error = %v", err)
	}

	_, attempts, err := searcher.Search(context.Background(), "")
	if !errors.Is(err, domain.ErrEgressSourceFailed) {
		t.Fatalf("Search() error = %v, want ErrEgressSourceFailed", err)
	}
	if !errors.Is(err, sourceErr) {
		t.Fatalf("Search() error = %v, want wrapped source error", err)
	}
	if attempts != 1 || calls != 1 {
		t.Fatalf("attempts = %d, calls = %d, want 1 and 1", attempts, calls)
	}
}
