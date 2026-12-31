package egress

import (
	"context"
	"errors"
	"net"
)

// Lease is an active egress route: the IP it reports and the dialer that sends
// traffic through that route. Close releases any resources held by the lease.
type Lease struct {
	IP          string
	DialContext func(ctx context.Context, network, addr string) (net.Conn, error)
	Close       func() error
}

// Provider acquires a candidate egress lease.
type Provider interface {
	Name() string
	Acquire(ctx context.Context) (Lease, error)
}

var (
	ErrIPUnchanged = errors.New("egress ip unchanged")
	ErrNoProxies   = errors.New("no manual proxies configured")
)
