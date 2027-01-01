package rotation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/egress"
)

const (
	DefaultRotationMaxAttempts = 5
	DefaultRotationMinInterval = 3 * time.Second
)

// Lease aliases egress.Lease so rotation callers do not need to import egress.
type Lease = egress.Lease

// Egress acquires a candidate egress lease from the configured source.
type Egress interface {
	Acquire(ctx context.Context) (egress.Lease, error)
}

// Pool checks whether a candidate satisfies R2.
type Pool interface {
	IsEligible(candidate, activeIP domain.IP) bool
}

// AttemptOutcome is the observability outcome of one candidate evaluation.
type AttemptOutcome string

const (
	AttemptOutcomeValid     AttemptOutcome = "valid"
	AttemptOutcomeBurned    AttemptOutcome = "burned"
	AttemptOutcomeUnchanged AttemptOutcome = "unchanged"
)

// Attempt describes one candidate evaluation during search.
type Attempt struct {
	Attempt   int
	Candidate domain.IP
	Outcome   AttemptOutcome
}

// AttemptObserver receives each candidate evaluation.
type AttemptObserver func(Attempt)

// SearchOptions configures a Searcher.
type SearchOptions struct {
	Egress      Egress
	Pool        Pool
	MaxAttempts int
	MinInterval time.Duration
	Now         func() time.Time
	Sleep       func(ctx context.Context, d time.Duration) error
}

// Searcher runs the R13 candidate search loop with the R12 egress interval.
type Searcher struct {
	egress      Egress
	pool        Pool
	maxAttempts int
	minInterval time.Duration
	now         func() time.Time
	sleep       func(ctx context.Context, d time.Duration) error

	mu         sync.Mutex
	lastObtain time.Time
}

// NewSearcher creates a candidate searcher.
func NewSearcher(opts SearchOptions) (*Searcher, error) {
	if opts.Egress == nil {
		return nil, fmt.Errorf("rotation: egress provider is required")
	}
	if opts.Pool == nil {
		return nil, fmt.Errorf("rotation: pool is required")
	}
	if opts.MinInterval < 0 {
		return nil, fmt.Errorf("rotation: min interval must not be negative")
	}
	maxAttempts := opts.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = DefaultRotationMaxAttempts
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	sleep := opts.Sleep
	if sleep == nil {
		sleep = sleepContext
	}
	return &Searcher{
		egress:      opts.Egress,
		pool:        opts.Pool,
		maxAttempts: maxAttempts,
		minInterval: opts.MinInterval,
		now:         now,
		sleep:       sleep,
	}, nil
}

// Search returns the first eligible candidate lease, or ErrNoValidCandidate after MaxAttempts.
func (s *Searcher) Search(ctx context.Context, activeIP domain.IP) (egress.Lease, int, error) {
	return s.SearchWithObserver(ctx, activeIP, nil)
}

// SearchWithObserver runs Search and reports every candidate evaluation.
func (s *Searcher) SearchWithObserver(ctx context.Context, activeIP domain.IP, observe AttemptObserver) (egress.Lease, int, error) {
	var lastRetry error
	for attempt := 1; attempt <= s.maxAttempts; attempt++ {
		if err := s.waitForEgress(ctx); err != nil {
			return egress.Lease{}, attempt - 1, err
		}

		lease, err := s.egress.Acquire(ctx)
		if err != nil {
			var retryable *egress.RetryableError
			if errors.As(err, &retryable) {
				lastRetry = err
				if attempt < s.maxAttempts && retryable.After > 0 {
					if sleepErr := s.sleep(ctx, retryable.After); sleepErr != nil {
						return egress.Lease{}, attempt, sleepErr
					}
				}
				continue
			}
			return egress.Lease{}, attempt, fmt.Errorf("%w: %w", domain.ErrEgressSourceFailed, err)
		}
		candidate := domain.IP(strings.TrimSpace(lease.IP))
		if candidate == "" {
			_ = closeLease(lease)
			return egress.Lease{}, attempt, fmt.Errorf("%w: empty candidate", domain.ErrEgressSourceFailed)
		}
		if candidate == activeIP {
			_ = closeLease(lease)
			if observe != nil {
				observe(Attempt{Attempt: attempt, Candidate: candidate, Outcome: AttemptOutcomeUnchanged})
			}
			continue
		}
		if s.pool.IsEligible(candidate, activeIP) {
			lease.IP = string(candidate)
			if observe != nil {
				observe(Attempt{Attempt: attempt, Candidate: candidate, Outcome: AttemptOutcomeValid})
			}
			return lease, attempt, nil
		}
		_ = closeLease(lease)
		if observe != nil {
			observe(Attempt{Attempt: attempt, Candidate: candidate, Outcome: AttemptOutcomeBurned})
		}
	}
	if lastRetry != nil {
		return egress.Lease{}, s.maxAttempts, fmt.Errorf("%w after %d attempts: %w", domain.ErrNoValidCandidate, s.maxAttempts, lastRetry)
	}
	return egress.Lease{}, s.maxAttempts, fmt.Errorf("%w after %d attempts", domain.ErrNoValidCandidate, s.maxAttempts)
}

func (s *Searcher) waitForEgress(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.lastObtain.IsZero() && s.minInterval > 0 {
		next := s.lastObtain.Add(s.minInterval)
		if now := s.now(); now.Before(next) {
			if err := s.sleep(ctx, next.Sub(now)); err != nil {
				return err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.lastObtain = s.now()
	return nil
}

func closeLease(lease egress.Lease) error {
	if lease.Close == nil {
		return nil
	}
	return lease.Close()
}
