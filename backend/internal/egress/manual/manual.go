package manual

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"rotator/backend/internal/egress"
)

const (
	defaultExitIPURL     = "https://api.ipify.org"
	defaultHealthTimeout = 2 * time.Second
)

// ExitIPLookup performs a neutral exit-IP check through the lease dialer.
type ExitIPLookup func(ctx context.Context, dial func(ctx context.Context, network, addr string) (net.Conn, error)) (string, error)

// Provider reads proxies from a file and returns leases round-robin.
type Provider struct {
	proxyFile string
	lookup    ExitIPLookup

	mu    sync.Mutex
	next  int
	cache map[string]string
}

// New creates a manual egress provider backed by proxyFile with the default
// neutral exit-IP lookup.
func New(proxyFile string) *Provider {
	return NewWithLookup(proxyFile, nil)
}

// NewWithLookup creates a manual egress provider with a custom exit-IP lookup.
func NewWithLookup(proxyFile string, lookup ExitIPLookup) *Provider {
	if lookup == nil {
		lookup = lookupExitIP
	}
	return &Provider{
		proxyFile: proxyFile,
		lookup:    lookup,
		cache:     make(map[string]string),
	}
}

// Name returns the provider name.
func (p *Provider) Name() string {
	return "manual"
}

// Health checks that the proxy file is readable and the first proxy host accepts
// a bounded TCP connection. No HTTP or OpenCode probe is sent (R14).
func (p *Provider) Health(ctx context.Context) bool {
	if err := ctx.Err(); err != nil {
		return false
	}
	proxies, err := readProxies(p.proxyFile)
	if err != nil || len(proxies) == 0 {
		return false
	}
	parsed, err := url.Parse(proxies[0])
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, defaultHealthTimeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", parsed.Host)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// Acquire returns the next proxy candidate in round-robin order as a lease.
// The exit IP is checked through the proxy on first use and cached per proxy.
func (p *Provider) Acquire(ctx context.Context) (egress.Lease, error) {
	if err := ctx.Err(); err != nil {
		return egress.Lease{}, err
	}
	proxies, err := readProxies(p.proxyFile)
	if err != nil {
		return egress.Lease{}, err
	}

	p.mu.Lock()
	idx := p.next % len(proxies)
	p.next = (idx + 1) % len(proxies)
	proxyURL := proxies[idx]
	cachedIP, ok := p.cache[proxyURL]
	p.mu.Unlock()

	dialer, err := egress.NewProxyDialer(proxyURL)
	if err != nil {
		return egress.Lease{}, fmt.Errorf("manual: proxy %q: %w", proxyURL, err)
	}
	closeFn := idempotentClose(dialer.Close)
	lease := egress.Lease{
		DialContext: dialer.DialContext,
		Close:       closeFn,
		Source:      "manual",
	}
	if ok && cachedIP != "" {
		lease.IP = cachedIP
		return lease, nil
	}

	ip, err := p.lookup(ctx, lease.DialContext)
	if err != nil {
		_ = closeFn()
		return egress.Lease{}, fmt.Errorf("manual: check exit ip through %q: %w", proxyURL, err)
	}
	ip = strings.TrimSpace(ip)
	if ip == "" {
		_ = closeFn()
		return egress.Lease{}, fmt.Errorf("manual: check exit ip through %q: empty ip", proxyURL)
	}
	p.mu.Lock()
	p.cache[proxyURL] = ip
	p.mu.Unlock()
	lease.IP = ip
	return lease, nil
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

func lookupExitIP(ctx context.Context, dial func(ctx context.Context, network, addr string) (net.Conn, error)) (string, error) {
	transport := &http.Transport{
		DialContext:         dial,
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, defaultExitIPURL, nil)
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

func readProxies(path string) ([]string, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("manual: proxy file path is empty")
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("manual: read proxy file %q: %w", path, err)
	}

	lines := strings.Split(string(contents), "\n")
	proxies := make([]string, 0, len(lines))
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parsed, err := url.Parse(line)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "socks5") {
			return nil, fmt.Errorf("manual: invalid proxy %q: expected http://host:port or socks5://host:port", line)
		}
		proxies = append(proxies, line)
	}
	if len(proxies) == 0 {
		return nil, egress.ErrNoProxies
	}
	return proxies, nil
}
