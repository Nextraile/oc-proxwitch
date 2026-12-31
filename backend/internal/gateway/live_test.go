//go:build live

package gateway

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/proxy"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/rotation"
)

const (
	liveDefaultAnthropicURL  = "https://opencode.ai/inference/anthropic/v1/messages"
	liveDefaultModelsURL     = "https://opencode.ai/inference/v1/models"
	liveDefaultAPIKey        = "public"
	liveDefaultClientVersion = "2.6.7"
	liveDefaultModel         = "big-pickle"
	liveModel                = "big-pickle"
)

type liveEngine struct {
	lease rotation.Lease
}

func (e *liveEngine) WaitForLease(context.Context, time.Duration) (rotation.Lease, error) {
	return e.lease, nil
}

func (e *liveEngine) BurnAndRotateAsync(context.Context, string, domain.BurnReason) error {
	return nil
}

func liveEnvDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func liveProxyHostPort(t *testing.T) string {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv("OPENCODE_LIVE_PROXY"))
	if raw == "" {
		t.Skip("live: OPENCODE_LIVE_PROXY unset; set socks5://host:port with a real proxy")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "socks5" || parsed.Hostname() == "" || parsed.Port() == "" ||
		parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		t.Fatalf("live: OPENCODE_LIVE_PROXY must be socks5://host:port, got %q", raw)
	}
	hostPort := net.JoinHostPort(parsed.Hostname(), parsed.Port())
	conn, err := net.DialTimeout("tcp", hostPort, 3*time.Second)
	if err != nil {
		t.Skipf("live: proxy %s unavailable: %v", hostPort, err)
	}
	_ = conn.Close()
	return hostPort
}

func liveUpstreamOptions(t *testing.T) UpstreamOptions {
	t.Helper()
	baseURL := strings.TrimSpace(os.Getenv("OPENCODE_UPSTREAM_URL"))
	if baseURL == "" {
		t.Fatalf("live: OPENCODE_UPSTREAM_URL is required (no config fallback; example https://opencode.ai/inference/openai/v1)")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		t.Fatalf("live: OPENCODE_UPSTREAM_URL must be a valid http(s) URL, got %q", baseURL)
	}
	return UpstreamOptions{
		BaseURL:       baseURL,
		AnthropicURL:  liveEnvDefault("OPENCODE_ANTHROPIC_URL", liveDefaultAnthropicURL),
		ModelsURL:     liveEnvDefault("OPENCODE_MODELS_URL", liveDefaultModelsURL),
		APIKey:        liveEnvDefault("OPENCODE_API_KEY", liveDefaultAPIKey),
		ClientVersion: liveEnvDefault("OPENCODE_CLIENT_VERSION", liveDefaultClientVersion),
		DefaultModel:  liveEnvDefault("OPENCODE_DEFAULT_MODEL", liveDefaultModel),
	}
}

func newLiveGateway(t *testing.T, hostPort string, opts UpstreamOptions) *Gateway {
	t.Helper()
	socksDialer, err := proxy.SOCKS5("tcp", hostPort, nil, proxy.Direct)
	if err != nil {
		t.Fatalf("live: create SOCKS5 dialer for %s: %v", hostPort, err)
	}
	dialContext := func(ctx context.Context, network, addr string) (net.Conn, error) {
		if contextDialer, ok := socksDialer.(proxy.ContextDialer); ok {
			return contextDialer.DialContext(ctx, network, addr)
		}
		return socksDialer.Dial(network, addr)
	}
	engine := &liveEngine{lease: rotation.Lease{
		IP:          hostPort,
		DialContext: dialContext,
		Close:       func() error { return nil },
	}}
	gw, err := New(engine, Options{
		Upstream:           opts,
		MaxRetries:         1,
		TimeoutRetryMax:    1,
		UpstreamTimeout:    60 * time.Second,
		StreamTimeout:      60 * time.Second,
		RotationWaitMax:    5 * time.Second,
		TimeoutBackoffBase: 100 * time.Millisecond,
		TimeoutBackoffMax:  time.Second,
	})
	if err != nil {
		t.Fatalf("live: create gateway: %v", err)
	}
	return gw
}

type liveResult struct {
	status int
	body   string
}

func liveRequest(gw *Gateway, method, path, body string) liveResult {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, req)
	return liveResult{status: rec.Code, body: rec.Body.String()}
}

func liveTruncate(raw string, max int) string {
	raw = strings.TrimSpace(raw)
	if len(raw) <= max {
		return raw
	}
	return raw[:max] + "...(truncated)"
}

func TestLiveUpstreamEndpoints(t *testing.T) {
	hostPort := liveProxyHostPort(t)
	upstreamOpts := liveUpstreamOptions(t)
	gw := newLiveGateway(t, hostPort, upstreamOpts)
	t.Logf("live config base_url=%s anthropic_url=%s models_url=%s client_version=%s default_model=%s model=%s",
		upstreamOpts.BaseURL, upstreamOpts.AnthropicURL, upstreamOpts.ModelsURL,
		upstreamOpts.ClientVersion, upstreamOpts.DefaultModel, liveModel)

	requests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{
			name:   "chat_completions",
			method: http.MethodPost,
			path:   "/v1/chat/completions",
			body:   `{"model":"` + liveModel + `","messages":[{"role":"user","content":"ping"}],"stream":false}`,
		},
		{
			name:   "messages",
			method: http.MethodPost,
			path:   "/v1/messages",
			body:   `{"model":"` + liveModel + `","max_tokens":16,"messages":[{"role":"user","content":"ping"}]}`,
		},
		{
			name:   "models",
			method: http.MethodGet,
			path:   "/v1/models",
		},
	}

	var modelsResult liveResult
	for _, tc := range requests {
		result := liveRequest(gw, tc.method, tc.path, tc.body)
		t.Logf("live endpoint=%s method=%s path=%s status=%d body=%s",
			tc.name, tc.method, tc.path, result.status, liveTruncate(result.body, 512))
		if tc.name == "models" {
			modelsResult = result
		}
	}

	if modelsResult.status != http.StatusOK {
		t.Logf("live /v1/models shape=not_checked status=%d", modelsResult.status)
		return
	}
	var payload struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(modelsResult.body), &payload); err != nil {
		t.Logf("live /v1/models shape_gap=invalid_json err=%v raw=%s", err, liveTruncate(modelsResult.body, 512))
		return
	}
	if len(payload.Data) == 0 {
		t.Logf("live /v1/models shape_gap=missing_or_empty_data raw=%s", liveTruncate(modelsResult.body, 512))
		return
	}
	for i, item := range payload.Data {
		if _, ok := item["id"]; !ok {
			t.Logf("live /v1/models shape_gap=item_%d_missing_id raw=%s", i, liveTruncate(modelsResult.body, 512))
			return
		}
	}
	t.Logf("live /v1/models shape=openai_data_id items=%d", len(payload.Data))
}
