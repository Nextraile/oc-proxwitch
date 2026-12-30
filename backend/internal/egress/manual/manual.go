package manual

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"

	"rotator/backend/internal/egress"
)

// Provider reads proxies from a file and returns them round-robin.
type Provider struct {
	proxyFile string

	mu   sync.Mutex
	next int
}

// New creates a manual egress provider backed by proxyFile.
func New(proxyFile string) *Provider {
	return &Provider{proxyFile: proxyFile}
}

// Name returns the provider name.
func (p *Provider) Name() string {
	return "manual"
}

// Obtain returns the next proxy candidate in round-robin order.
func (p *Provider) Obtain(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	proxies, err := readProxies(p.proxyFile)
	if err != nil {
		return "", err
	}

	p.mu.Lock()
	idx := p.next % len(proxies)
	p.next = (idx + 1) % len(proxies)
	candidate := proxies[idx]
	p.mu.Unlock()
	return candidate, nil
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
