package rotation

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBackoffDelay(t *testing.T) {
	cases := []struct {
		name  string
		retry int
		base  time.Duration
		max   time.Duration
		want  time.Duration
	}{
		{name: "first retry", retry: 1, base: time.Second, max: 8 * time.Second, want: time.Second},
		{name: "second retry", retry: 2, base: time.Second, max: 8 * time.Second, want: 2 * time.Second},
		{name: "third retry", retry: 3, base: time.Second, max: 8 * time.Second, want: 4 * time.Second},
		{name: "fourth retry", retry: 4, base: time.Second, max: 8 * time.Second, want: 8 * time.Second},
		{name: "capped", retry: 5, base: time.Second, max: 8 * time.Second, want: 8 * time.Second},
		{name: "custom cap", retry: 3, base: time.Second, max: 3 * time.Second, want: 3 * time.Second},
		{name: "zero base", retry: 2, base: 0, max: time.Second, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := BackoffDelay(tc.retry, tc.base, tc.max); got != tc.want {
				t.Fatalf("BackoffDelay(%d, %v, %v) = %v, want %v", tc.retry, tc.base, tc.max, got, tc.want)
			}
		})
	}
}

func TestRetryTimeoutSucceedsWithoutBurning_R16(t *testing.T) {
	attempts := 0
	var delays []time.Duration
	cfg := RetryConfig{
		MaxRetries: 3,
		BaseDelay:  time.Second,
		MaxDelay:   8 * time.Second,
		Sleep: func(_ context.Context, d time.Duration) error {
			delays = append(delays, d)
			return nil
		},
	}

	err := RetryTimeout(context.Background(), cfg, func(context.Context) error {
		attempts++
		if attempts == 1 {
			return context.DeadlineExceeded
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RetryTimeout() error = %v", err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if len(delays) != 2 || delays[0] != time.Second || delays[1] != 2*time.Second {
		t.Fatalf("delays = %v, want [1s 2s]", delays)
	}
}

func TestRetryTimeoutExhaustedBurnsAfterAllRetries_R16(t *testing.T) {
	attempts := 0
	var delays []time.Duration
	cfg := RetryConfig{
		MaxRetries: 3,
		BaseDelay:  time.Second,
		MaxDelay:   2 * time.Second,
		Sleep: func(_ context.Context, d time.Duration) error {
			delays = append(delays, d)
			return nil
		},
	}

	err := RetryTimeout(context.Background(), cfg, func(context.Context) error {
		attempts++
		return context.DeadlineExceeded
	})
	if !errors.Is(err, ErrTimeoutRetriesExhausted) {
		t.Fatalf("RetryTimeout() error = %v, want ErrTimeoutRetriesExhausted", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("RetryTimeout() error = %v, want wrapped deadline error", err)
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
	if len(delays) != 3 || delays[0] != time.Second || delays[1] != 2*time.Second || delays[2] != 2*time.Second {
		t.Fatalf("delays = %v, want [1s 2s 2s]", delays)
	}
}

func TestRetryTimeoutStopsOnNonTimeoutError(t *testing.T) {
	attempts := 0
	cfg := RetryConfig{
		MaxRetries: 3,
		BaseDelay:  time.Second,
		Sleep:      func(context.Context, time.Duration) error { return nil },
	}
	nonTimeout := errors.New("connection refused")

	err := RetryTimeout(context.Background(), cfg, func(context.Context) error {
		attempts++
		return nonTimeout
	})
	if !errors.Is(err, nonTimeout) {
		t.Fatalf("RetryTimeout() error = %v, want non-timeout error", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

func TestRetryTimeoutStopsOnCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	attempts := 0
	cfg := RetryConfig{
		MaxRetries: 3,
		BaseDelay:  time.Second,
		Sleep:      func(context.Context, time.Duration) error { return nil },
	}

	err := RetryTimeout(ctx, cfg, func(context.Context) error {
		attempts++
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RetryTimeout() error = %v, want context.Canceled", err)
	}
	if attempts != 0 {
		t.Fatalf("attempts = %d, want 0", attempts)
	}
}

func TestRetryTimeoutZeroRetriesExhausted(t *testing.T) {
	attempts := 0
	err := RetryTimeout(context.Background(), RetryConfig{MaxRetries: 0}, func(context.Context) error {
		attempts++
		return nil
	})
	if !errors.Is(err, ErrTimeoutRetriesExhausted) {
		t.Fatalf("RetryTimeout() error = %v, want ErrTimeoutRetriesExhausted", err)
	}
	if attempts != 0 {
		t.Fatalf("attempts = %d, want 0", attempts)
	}
}

func TestRetryTimeoutPropagatesSleepCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cfg := RetryConfig{
		MaxRetries: 1,
		BaseDelay:  time.Hour,
		Sleep: func(context.Context, time.Duration) error {
			cancel()
			return context.Canceled
		},
	}
	err := RetryTimeout(ctx, cfg, func(context.Context) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RetryTimeout() error = %v, want context.Canceled", err)
	}
}
