package warp

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"sync"

	"rotator/backend/internal/egress"
)

// IPLookup returns the current public egress IP.
type IPLookup func(ctx context.Context) (string, error)

// Provider rotates the WARP egress IP using a configured warp-cli command sequence.
type Provider struct {
	command  string
	lookup   IPLookup
	proxyURL string
}

// New creates a WARP egress provider using the default system route (TUN mode).
func New(command string, lookup IPLookup) *Provider {
	return &Provider{command: command, lookup: lookup}
}

// NewWithProxy creates a WARP egress provider that routes lease traffic through
// an HTTP proxy URL (for example http://127.0.0.1:40000).
func NewWithProxy(command string, lookup IPLookup, proxyURL string) *Provider {
	return &Provider{command: command, lookup: lookup, proxyURL: strings.TrimSpace(proxyURL)}
}

// Name returns the provider name.
func (p *Provider) Name() string {
	return "warp"
}

// Acquire rotates the WARP IP, verifies it changed, and returns a lease routed
// through the configured egress path.
func (p *Provider) Acquire(ctx context.Context) (egress.Lease, error) {
	if strings.TrimSpace(p.command) == "" {
		return egress.Lease{}, fmt.Errorf("warp: rotate command is empty")
	}
	if p.lookup == nil {
		return egress.Lease{}, fmt.Errorf("warp: ip lookup is required")
	}
	var proxyDialer *egress.ProxyDialer
	if p.proxyURL != "" {
		dialer, err := egress.NewProxyDialer(p.proxyURL)
		if err != nil {
			return egress.Lease{}, fmt.Errorf("warp: proxy configuration: %w", err)
		}
		proxyDialer = dialer
	}

	before, err := p.lookup(ctx)
	if err != nil {
		return egress.Lease{}, fmt.Errorf("warp: lookup ip before rotate: %w", err)
	}
	before = strings.TrimSpace(before)
	if before == "" {
		return egress.Lease{}, fmt.Errorf("warp: lookup returned empty ip before rotate")
	}

	cmd := exec.CommandContext(ctx, "sh", "-c", p.command)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return egress.Lease{}, fmt.Errorf("warp: run rotate command: %w: %s", err, strings.TrimSpace(string(output)))
	}

	after, err := p.lookup(ctx)
	if err != nil {
		return egress.Lease{}, fmt.Errorf("warp: lookup ip after rotate: %w", err)
	}
	after = strings.TrimSpace(after)
	if after == "" {
		return egress.Lease{}, fmt.Errorf("warp: lookup returned empty ip after rotate")
	}
	if after == before {
		return egress.Lease{}, fmt.Errorf("%w: before=%s after=%s", egress.ErrIPUnchanged, before, after)
	}

	closeFn := func() error { return nil }
	if proxyDialer != nil {
		closeFn = idempotentClose(proxyDialer.Close)
	}
	return egress.Lease{
		IP:          after,
		DialContext: dialContextFor(proxyDialer),
		Close:       closeFn,
	}, nil
}

func dialContextFor(dialer *egress.ProxyDialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if dialer == nil {
		return nil
	}
	return dialer.DialContext
}

func idempotentClose(closeFn func() error) func() error {
	var once sync.Once
	var err error
	return func() error {
		once.Do(func() {
			if closeFn != nil {
				err = closeFn()
			}
		})
		return err
	}
}
