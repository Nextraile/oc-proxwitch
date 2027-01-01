package gateway

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"time"

	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"golang.org/x/net/proxy"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/rotation"
)

type leaseDialer struct {
	dial func(ctx context.Context, network, addr string) (net.Conn, error)
}

func (d *leaseDialer) Dial(network, addr string) (net.Conn, error) {
	return d.dial(context.Background(), network, addr)
}

func (d *leaseDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return d.dial(ctx, network, addr)
}

type clientKey struct {
	ip      string
	dial    uintptr
	profile string
}

type clientCache struct {
	mu     sync.Mutex
	key    clientKey
	client tls_client.HttpClient
}

// Forwarder sends upstream requests through the lease's dialer with the
// configured TLS profile.
type Forwarder struct {
	upstream *Upstream
	clients  clientCache
}

// NewForwarder creates a lease-aware forwarder.
func NewForwarder(upstream *Upstream) *Forwarder {
	return &Forwarder{upstream: upstream}
}

func (c *clientCache) get(f *Forwarder, lease rotation.Lease, profile profileDefinition) (tls_client.HttpClient, error) {
	key := clientKey{ip: lease.IP, profile: profile.name}
	if lease.DialContext != nil {
		key.dial = reflect.ValueOf(lease.DialContext).Pointer()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != nil && c.key == key {
		return c.client, nil
	}
	client, err := f.newClient(lease, profile)
	if err != nil {
		return nil, err
	}
	if c.client != nil {
		c.client.CloseIdleConnections()
	}
	c.client = client
	c.key = key
	return client, nil
}

func (f *Forwarder) newClient(lease rotation.Lease, profile profileDefinition) (tls_client.HttpClient, error) {
	dial := lease.DialContext
	if dial == nil {
		defaultDialer := &net.Dialer{Timeout: 30 * time.Second}
		dial = defaultDialer.DialContext
	}
	factory := tls_client.ProxyDialerFactory(func(
		_ string, _ time.Duration, _ *net.TCPAddr, _ fhttp.Header, _ tls_client.Logger,
	) (proxy.ContextDialer, error) {
		return &leaseDialer{dial: dial}, nil
	})
	options := []tls_client.HttpClientOption{
		tls_client.WithTimeoutSeconds(0),
		tls_client.WithClientProfile(profile.client),
		tls_client.WithNotFollowRedirects(),
		tls_client.WithProxyDialerFactory(factory),
	}
	if !profile.http2 {
		options = append(options, tls_client.WithForceHttp1())
	}
	client, err := tls_client.NewHttpClient(tls_client.NewNoopLogger(), options...)
	if err != nil {
		return nil, fmt.Errorf("gateway: create upstream client: %w", err)
	}
	return client, nil
}

// Do sends one upstream request through lease. The caller must call cancel
// after consuming the response body.
func (f *Forwarder) Do(
	ctx context.Context,
	lease rotation.Lease,
	plan *RequestPlan,
	body io.Reader,
	contentLength int64,
	timeout time.Duration,
) (*fhttp.Response, func(), error) {
	attemptCtx, cancel := context.WithTimeout(ctx, timeout)
	client, err := f.clients.get(f, lease, plan.Profile)
	if err != nil {
		cancel()
		return nil, func() {}, err
	}
	req, err := fhttp.NewRequestWithContext(attemptCtx, plan.Method, plan.Target, body)
	if err != nil {
		cancel()
		return nil, func() {}, fmt.Errorf("gateway: build upstream request: %w", err)
	}
	for key, values := range plan.Headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	req.Host = plan.Host
	if body != nil && contentLength > 0 {
		req.ContentLength = contentLength
	}
	resp, err := client.Do(req)
	if err != nil {
		cancel()
		return nil, func() {}, err
	}
	return resp, cancel, nil
}

func classifyGatewayError(err error) domain.BurnReason {
	if err == nil {
		return ""
	}
	if errors.Is(err, rotation.ErrTimeoutRetriesExhausted) {
		return domain.BurnReasonTimeout
	}
	decision := rotation.ClassifyError(err)
	if decision.Reason != "" && (decision.Burn || decision.Retry) {
		return decision.Reason
	}
	return domain.BurnReasonConnectionFailed
}

func probeOutcomeForError(err error) string {
	if rotation.IsTimeoutError(err) || errors.Is(err, rotation.ErrTimeoutRetriesExhausted) {
		return "timeout"
	}
	return "connection_failed"
}

func statusClass(status int) string {
	if status < 100 || status > 999 {
		return "unknown"
	}
	return fmt.Sprintf("%dxx", status/100)
}

func responseCategory(status int) string {
	switch {
	case status == http.StatusTooManyRequests:
		return "quota"
	case status < 400:
		return "success"
	default:
		return "passthrough"
	}
}

func discardResponse(resp *fhttp.Response, cancel func()) {
	if resp != nil && resp.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32*1024))
		_ = resp.Body.Close()
	}
	if cancel != nil {
		cancel()
	}
}

var hopByHopHeaders = map[string]bool{
	"Connection":          true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailer":             true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
	"Content-Length":      true,
}

var safeErrorHeaders = map[string]bool{
	"Content-Type":          true,
	"Retry-After":           true,
	"X-Request-Id":          true,
	"X-Ratelimit-Limit":     true,
	"X-Ratelimit-Remaining": true,
	"X-Ratelimit-Reset":     true,
	"Cf-Ray":                true,
}

func copySuccessHeaders(dst http.Header, src fhttp.Header) {
	for key, values := range src {
		if hopByHopHeaders[http.CanonicalHeaderKey(key)] {
			continue
		}
		for _, value := range values {
			dst.Add(key, value)
		}
	}
}

func copyErrorHeaders(dst http.Header, src fhttp.Header) {
	for key, values := range src {
		if !safeErrorHeaders[http.CanonicalHeaderKey(key)] {
			continue
		}
		for _, value := range values {
			dst.Add(key, value)
		}
	}
}

func isSSE(headers fhttp.Header) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(headers.Get("Content-Type"))), "text/event-stream")
}

func writePlain(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, message)
}

func writeServiceUnavailable(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "1")
	writePlain(w, http.StatusServiceUnavailable, "service unavailable")
}

func writeBadGateway(w http.ResponseWriter) {
	writePlain(w, http.StatusBadGateway, "bad gateway")
}

// ErrDirectEgressBlocked is returned when outbound proxying is required but the
// active lease has no dialer.
var ErrDirectEgressBlocked = errors.New("no outbound proxy configured; refusing direct egress")

// ValidateLease refuses direct outbound egress outside explicit TUN mode.
func (g *Gateway) ValidateLease(lease rotation.Lease) error {
	if lease.DialContext == nil && g.opts.EgressMode != "tun" {
		return ErrDirectEgressBlocked
	}
	return nil
}

func writeDirectEgressBlocked(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	_, _ = io.WriteString(w, `{"error":"no outbound proxy configured; refusing direct egress"}`)
}
