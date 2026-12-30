package rotation

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	DefaultTimeoutRetryMax    = 3
	DefaultTimeoutBackoffBase = time.Second
	DefaultTimeoutBackoffMax  = 8 * time.Second
)

// ErrTimeoutRetriesExhausted is returned when every timeout retry fails.
var ErrTimeoutRetriesExhausted = errors.New("timeout retries exhausted")

// RetryConfig controls timeout retry backoff (R16).
type RetryConfig struct {
	// MaxRetries is the number of retry attempts after the initial timeout.
	MaxRetries int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
	// Sleep is optional; defaults to waiting with a context-aware timer.
	Sleep func(ctx context.Context, d time.Duration) error
}

// BackoffDelay returns the exponential delay before retry number retry (1-based), capped at MaxDelay.
func BackoffDelay(retry int, base, max time.Duration) time.Duration {
	if retry < 1 {
		retry = 1
	}
	if base <= 0 {
		return 0
	}
	delay := base
	for i := 1; i < retry; i++ {
		if max > 0 && delay >= max {
			return max
		}
		if delay > (1<<62)/2 {
			if max > 0 {
				return max
			}
			return delay
		}
		delay *= 2
		if max > 0 && delay > max {
			delay = max
		}
	}
	if max > 0 && delay > max {
		return max
	}
	return delay
}

// RetryTimeout retries a timed-out request with the same IP using exponential backoff.
// It returns nil if any retry succeeds, the original error if it is not a timeout,
// or ErrTimeoutRetriesExhausted when all retries time out.
func RetryTimeout(ctx context.Context, cfg RetryConfig, attempt func(context.Context) error) error {
	if attempt == nil {
		return fmt.Errorf("retry: attempt must not be nil")
	}
	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	sleep := cfg.Sleep
	if sleep == nil {
		sleep = sleepContext
	}

	var lastErr error
	for retry := 1; retry <= maxRetries; retry++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		delay := BackoffDelay(retry, cfg.BaseDelay, cfg.MaxDelay)
		if err := sleep(ctx, delay); err != nil {
			return err
		}

		err := attempt(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !IsTimeoutError(err) {
			return err
		}
		lastErr = err
	}

	if lastErr != nil {
		return fmt.Errorf("%w: %w", ErrTimeoutRetriesExhausted, lastErr)
	}
	return ErrTimeoutRetriesExhausted
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
