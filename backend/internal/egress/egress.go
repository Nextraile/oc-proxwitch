package egress

import (
	"context"
	"errors"
)

// Provider obtains a candidate egress IP.
type Provider interface {
	Name() string
	Obtain(ctx context.Context) (ip string, err error)
}

var (
	ErrIPUnchanged = errors.New("egress ip unchanged")
	ErrNoProxies   = errors.New("no manual proxies configured")
)
