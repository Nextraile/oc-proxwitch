package warp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"time"

	"rotator/backend/internal/egress"
)

const (
	defaultControlCooldown  = 15 * time.Second
	defaultControlTimeout   = 60 * time.Second
	defaultTraceURL         = "https://www.cloudflare.com/cdn-cgi/trace"
	defaultTraceTimeout     = 10 * time.Second
	defaultHealthTimeout    = 2 * time.Second
	controlResponseMaxBytes = 1 << 20
	traceResponseMaxBytes   = 1 << 16
)

var (
	errStaticSingleIP = errors.New("static egress has a single IP; configure WARP_ROTATE_URL or use manual proxies")
	errStatusNotReady = errors.New("warp: control status not ready")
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

// Health reports whether the CLI provider is configured and any proxy is reachable.
func (p *Provider) Health(ctx context.Context) bool {
	if err := ctx.Err(); err != nil {
		return false
	}
	if strings.TrimSpace(p.command) == "" || p.lookup == nil {
		return false
	}
	if p.proxyURL == "" {
		return true
	}
	return dialProxyHost(ctx, p.proxyURL)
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
		Source:      "warp",
	}, nil
}

// ControlOptions configures the WARP rotating-proxy control API provider.
type ControlOptions struct {
	ProxyAddr       string
	RotateURL       string
	Token           string
	Cooldown        time.Duration
	HTTPClient      *http.Client
	VerifyTrace     bool
	TraceURL        string
	OnTraceVerified func(ip string)
}

// WARPControlProvider rotates the WARP exit IP through the wrapper control API.
type WARPControlProvider struct {
	proxyAddr       string
	rotateURL       string
	statusURL       string
	healthURL       string
	traceURL        string
	token           string
	cooldown        time.Duration
	client          *http.Client
	verifyTrace     bool
	onTraceVerified func(ip string)
	initErr         error
}

type controlStatusResponse struct {
	WarpConnected bool    `json:"warp_connected"`
	Rotating      bool    `json:"rotating"`
	EgressIP      *string `json:"egress_ip"`
}

type controlRotateResponse struct {
	OK       bool `json:"ok"`
	Cooldown bool `json:"cooldown"`
}

// NewControlProvider creates a WARP control-api provider.
func NewControlProvider(opts ControlOptions) *WARPControlProvider {
	p := &WARPControlProvider{
		proxyAddr:       strings.TrimSpace(opts.ProxyAddr),
		rotateURL:       strings.TrimSpace(opts.RotateURL),
		traceURL:        strings.TrimSpace(opts.TraceURL),
		token:           strings.TrimSpace(opts.Token),
		cooldown:        opts.Cooldown,
		client:          opts.HTTPClient,
		verifyTrace:     opts.VerifyTrace,
		onTraceVerified: opts.OnTraceVerified,
	}
	if p.traceURL == "" {
		p.traceURL = defaultTraceURL
	}
	if p.cooldown <= 0 {
		p.cooldown = defaultControlCooldown
	}
	if p.client == nil {
		p.client = &http.Client{Timeout: defaultControlTimeout}
	}
	p.initErr = p.configure()
	return p
}

func (p *WARPControlProvider) configure() error {
	if p.proxyAddr == "" {
		return fmt.Errorf("warp: control-api proxy address is required (http:// proxy URL)")
	}
	proxyURL, err := url.Parse(p.proxyAddr)
	if err != nil || proxyURL.Host == "" || proxyURL.Hostname() == "" || proxyURL.Scheme != "http" {
		return fmt.Errorf("warp: control-api proxy address must be an http:// proxy URL, got %q", p.proxyAddr)
	}
	rotateURL, err := url.Parse(p.rotateURL)
	if err != nil || rotateURL.Host == "" || rotateURL.Hostname() == "" || (rotateURL.Scheme != "http" && rotateURL.Scheme != "https") {
		return fmt.Errorf("warp: control rotate URL must be a valid http(s) URL, got %q", p.rotateURL)
	}
	traceURL, err := url.Parse(p.traceURL)
	if err != nil || traceURL.Host == "" || traceURL.Hostname() == "" || (traceURL.Scheme != "http" && traceURL.Scheme != "https") {
		return fmt.Errorf("warp: trace URL must be a valid http(s) URL, got %q", p.traceURL)
	}
	origin := rotateURL.Scheme + "://" + rotateURL.Host
	p.statusURL = origin + "/_status"
	p.healthURL = origin + "/health"
	return nil
}

// Name returns the provider name.
func (p *WARPControlProvider) Name() string {
	return "warp"
}

// HealthURL returns the wrapper health endpoint derived from the rotate URL.
func (p *WARPControlProvider) HealthURL() string {
	return p.healthURL
}

// Health reports wrapper health using /_status only (no OpenCode probe; R14).
// It requires warp_connected=true, rotating=false, and a non-empty egress_ip.
func (p *WARPControlProvider) Health(ctx context.Context) bool {
	if p.initErr != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, defaultHealthTimeout)
	defer cancel()
	_, err := p.status(ctx)
	return err == nil
}

// Acquire performs one control-api rotation: read status, POST rotate, and
// verify the exit IP changed before returning a lease.
func (p *WARPControlProvider) Acquire(ctx context.Context) (egress.Lease, error) {
	if p.initErr != nil {
		return egress.Lease{}, p.initErr
	}
	if err := ctx.Err(); err != nil {
		return egress.Lease{}, err
	}
	beforeIP, err := p.status(ctx)
	if err != nil {
		return egress.Lease{}, err
	}
	if err := p.rotate(ctx); err != nil {
		return egress.Lease{}, err
	}
	afterIP, err := p.status(ctx)
	if err != nil {
		return egress.Lease{}, err
	}
	if afterIP == beforeIP {
		return egress.Lease{}, &egress.RetryableError{Err: egress.ErrIPUnchanged, After: p.cooldown}
	}
	dialer, err := egress.NewProxyDialer(p.proxyAddr)
	if err != nil {
		return egress.Lease{}, fmt.Errorf("warp: proxy configuration: %w", err)
	}
	closeFn := idempotentClose(dialer.Close)
	verifiedIP := afterIP
	if p.verifyTrace {
		verifiedIP, err = p.verifyLeaseTrace(ctx, dialer.DialContext, beforeIP)
		if err != nil {
			_ = closeFn()
			return egress.Lease{}, err
		}
	}
	lease := egress.Lease{
		IP:            afterIP,
		DialContext:   dialer.DialContext,
		Close:         closeFn,
		Source:        "warp",
		TraceChecked:  p.verifyTrace,
		TraceVerified: p.verifyTrace,
	}
	if p.verifyTrace && p.onTraceVerified != nil {
		p.onTraceVerified(verifiedIP)
	}
	return lease, nil
}

func (p *WARPControlProvider) verifyLeaseTrace(
	ctx context.Context,
	dial func(ctx context.Context, network, addr string) (net.Conn, error),
	previousIP string,
) (string, error) {
	traceCtx, cancel := context.WithTimeout(ctx, defaultTraceTimeout)
	defer cancel()
	transport := &http.Transport{
		DialContext:         dial,
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: defaultTraceTimeout,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: defaultTraceTimeout}
	req, err := http.NewRequestWithContext(traceCtx, http.MethodGet, p.traceURL, nil)
	if err != nil {
		return "", p.traceError(fmt.Errorf("build trace request: %w", err))
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", p.traceError(fmt.Errorf("trace request: %w", err))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, traceResponseMaxBytes))
	if err != nil {
		return "", p.traceError(fmt.Errorf("read trace response: %w", err))
	}
	if resp.StatusCode != http.StatusOK {
		return "", p.traceError(fmt.Errorf("trace returned HTTP %d: %s", resp.StatusCode, summarizeControlBody(body)))
	}
	warpOn, ip := parseTraceResponse(string(body))
	if !warpOn {
		return "", p.traceError(errors.New("trace missing warp=on"))
	}
	if ip == "" {
		return "", p.traceError(errors.New("trace missing ip"))
	}
	if ip == previousIP {
		return "", p.traceError(fmt.Errorf("trace ip unchanged: %s", ip))
	}
	return ip, nil
}

func (p *WARPControlProvider) traceError(err error) error {
	return &egress.RetryableError{
		Err:   fmt.Errorf("warp: %w: %v", egress.ErrTraceVerificationFailed, err),
		After: p.cooldown,
	}
}

func parseTraceResponse(body string) (warpOn bool, ip string) {
	for _, line := range strings.Split(body, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "warp":
			if strings.TrimSpace(value) == "on" {
				warpOn = true
			}
		case "ip":
			ip = strings.TrimSpace(value)
		}
	}
	return warpOn, ip
}

func (p *WARPControlProvider) status(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.statusURL, nil)
	if err != nil {
		return "", fmt.Errorf("warp: build control status request: %w", err)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return "", p.wrapControlError(ctx, "control status request", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, controlResponseMaxBytes))
	if err != nil {
		return "", p.wrapControlError(ctx, "read control status response", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("warp: control status returned HTTP %d: %s", resp.StatusCode, summarizeControlBody(body))
	}
	var status controlStatusResponse
	if err := json.Unmarshal(body, &status); err != nil {
		return "", fmt.Errorf("warp: decode control status response: %w", err)
	}
	if !status.WarpConnected || status.Rotating || status.EgressIP == nil {
		return "", &egress.RetryableError{Err: errStatusNotReady, After: time.Second}
	}
	ip := strings.TrimSpace(*status.EgressIP)
	if ip == "" {
		return "", &egress.RetryableError{Err: errStatusNotReady, After: time.Second}
	}
	return ip, nil
}

func (p *WARPControlProvider) rotate(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.rotateURL, nil)
	if err != nil {
		return fmt.Errorf("warp: build control rotate request: %w", err)
	}
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return p.wrapControlError(ctx, "control rotate request", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, controlResponseMaxBytes))
	if err != nil {
		return p.wrapControlError(ctx, "read control rotate response", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("warp: control rotate unauthorized (HTTP 401): configure WARP_ROTATE_TOKEN to match the wrapper token")
	}
	var payload controlRotateResponse
	decodeErr := json.Unmarshal(body, &payload)
	if decodeErr == nil && payload.Cooldown {
		return &egress.RetryableError{Err: egress.ErrCooldown, After: p.cooldown}
	}
	if resp.StatusCode == http.StatusOK && decodeErr == nil && payload.OK && !payload.Cooldown {
		return nil
	}
	if decodeErr != nil {
		return fmt.Errorf("warp: decode control rotate response (HTTP %d): %w: %s", resp.StatusCode, decodeErr, summarizeControlBody(body))
	}
	return fmt.Errorf("warp: control rotate failed (HTTP %d, ok=%t): %s", resp.StatusCode, payload.OK, summarizeControlBody(body))
}

func (p *WARPControlProvider) wrapControlError(ctx context.Context, action string, err error) error {
	wrapped := fmt.Errorf("warp: %s: %w", action, err)
	if ctx.Err() != nil {
		return wrapped
	}
	var netErr net.Error
	if (errors.As(err, &netErr) && netErr.Timeout()) || errors.Is(err, context.DeadlineExceeded) {
		return &egress.RetryableError{Err: wrapped, After: p.cooldown}
	}
	return wrapped
}

func summarizeControlBody(body []byte) string {
	text := strings.Join(strings.Fields(strings.TrimSpace(string(body))), " ")
	if text == "" {
		return "(empty body)"
	}
	if len(text) > 200 {
		return text[:200] + "...(truncated)"
	}
	return text
}

// StaticProxyProvider routes egress through a pre-existing proxy without
// running warp-cli or checking IP changes.
type StaticProxyProvider struct {
	proxyURL string
	lookup   ProxyIPLookup

	mu       sync.Mutex
	acquired bool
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

// Health reports whether the configured static proxy host accepts TCP connections.
func (p *StaticProxyProvider) Health(ctx context.Context) bool {
	if err := ctx.Err(); err != nil {
		return false
	}
	return dialProxyHost(ctx, p.proxyURL)
}

func dialProxyHost(ctx context.Context, rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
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

// Acquire returns a lease routed through the configured proxy using its current
// exit IP. Static mode succeeds only once; later acquisitions fail fast because
// this egress source cannot rotate to a new IP.
func (p *StaticProxyProvider) Acquire(ctx context.Context) (egress.Lease, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.acquired {
		return egress.Lease{}, errStaticSingleIP
	}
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
	p.acquired = true
	return egress.Lease{
		IP:          ip,
		DialContext: dialer.DialContext,
		Close:       closeFn,
		Source:      "warp",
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
