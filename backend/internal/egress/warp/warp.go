package warp

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"

	"rotator/backend/internal/egress"
)

// IPLookup returns the current public egress IP.
type IPLookup func(ctx context.Context) (string, error)

// ProxyIPLookup resolves the public exit IP through a proxy dial function.
type ProxyIPLookup func(ctx context.Context, dial func(ctx context.Context, network, addr string) (net.Conn, error)) (string, error)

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

// StaticProxyProvider routes egress through a pre-existing proxy without
// running warp-cli or checking IP changes.
type StaticProxyProvider struct {
	proxyURL string
	lookup   ProxyIPLookup
}

// NewStaticProxy creates a static WARP proxy provider. A nil lookup uses the
// default https://api.ipify.org exit-IP lookup through the proxy dialer.
func NewStaticProxy(proxyURL string, lookup ProxyIPLookup) *StaticProxyProvider {
	if lookup == nil {
		lookup = lookupProxyExitIP
	}
	return &StaticProxyProvider{
		proxyURL: strings.TrimSpace(proxyURL),
		lookup:   lookup,
	}
}

// Name returns the provider name.
func (p *StaticProxyProvider) Name() string {
	return "warp"
}

// Acquire returns a lease routed through the configured proxy using its current
// exit IP. It does not require WARP_ROTATE_COMMAND or an IP change.
func (p *StaticProxyProvider) Acquire(ctx context.Context) (egress.Lease, error) {
	if err := ctx.Err(); err != nil {
		return egress.Lease{}, err
	}
	if p.proxyURL == "" {
		return egress.Lease{}, fmt.Errorf("warp: proxy address is empty")
	}
	dialer, err := egress.NewProxyDialer(p.proxyURL)
	if err != nil {
		return egress.Lease{}, fmt.Errorf("warp: proxy configuration: %w", err)
	}
	closeFn := idempotentClose(dialer.Close)
	ip, err := p.lookup(ctx, dialer.DialContext)
	if err != nil {
		_ = closeFn()
		return egress.Lease{}, fmt.Errorf("warp: lookup exit ip through proxy: %w", err)
	}
	ip = strings.TrimSpace(ip)
	if ip == "" {
		_ = closeFn()
		return egress.Lease{}, fmt.Errorf("warp: lookup exit ip through proxy: empty ip")
	}
	return egress.Lease{
		IP:          ip,
		DialContext: dialer.DialContext,
		Close:       closeFn,
	}, nil
}

func lookupProxyExitIP(ctx context.Context, dial func(ctx context.Context, network, addr string) (net.Conn, error)) (string, error) {
	transport := &http.Transport{
		DialContext:         dial,
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.ipify.org", nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("exit ip lookup status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	if err != nil {
		return "", err
	}
	ip := strings.TrimSpace(string(body))
	if ip == "" {
		return "", fmt.Errorf("exit ip lookup returned empty response")
	}
	return ip, nil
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
