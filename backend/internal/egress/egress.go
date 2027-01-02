package egress

import (
	"context"
	"errors"
	"net"
	"time"
)

// Lease is an active egress route: the IP it reports and the dialer that sends
// traffic through that route. Close releases any resources held by the lease.
type Lease struct {
	IP            string
	DialContext   func(ctx context.Context, network, addr string) (net.Conn, error)
	Close         func() error
	Source        string
	TraceChecked  bool
	TraceVerified bool
}

// Provider acquires a candidate egress lease.
type Provider interface {
	Name() string
	Acquire(ctx context.Context) (Lease, error)
}

// HealthChecker reports whether an egress provider is currently healthy.
type HealthChecker interface {
	Health(ctx context.Context) bool
}

// RetryableError marks an egress source failure that a caller may retry after
// After. Err carries the underlying cause.
type RetryableError struct {
	Err   error
	After time.Duration
}

func (e *RetryableError) Error() string {
	if e.Err == nil {
		return "retryable egress error"
	}
	return e.Err.Error()
}

func (e *RetryableError) Unwrap() error { return e.Err }

// Is preserves errors.Is matching against the wrapped cause.
func (e *RetryableError) Is(target error) bool { return errors.Is(e.Err, target) }

var (
	ErrCooldown                = errors.New("egress rotate cooldown")
	ErrIPUnchanged             = errors.New("egress ip unchanged")
	ErrNoProxies               = errors.New("no manual proxies configured")
	ErrTraceVerificationFailed = errors.New("egress trace verification failed")
)
