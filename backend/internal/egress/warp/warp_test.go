package warp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rotator/backend/internal/egress"
)

const defaultRotateCommand = "warp-cli disconnect && warp-cli registration delete && warp-cli registration new && warp-cli connect"

func installFakeWarpCLI(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "warp.log")
	script := `#!/bin/sh
if [ -n "${WARP_FAKE_FAIL:-}" ]; then
  echo "fake warp failure" >&2
  exit 7
fi
printf '%s\n' "$*" >> "${WARP_FAKE_LOG}"
`
	scriptPath := filepath.Join(dir, "warp-cli")
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake warp-cli: %v", err)
	}
	t.Setenv("WARP_FAKE_LOG", logPath)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

func sequenceLookup(ips ...string) IPLookup {
	idx := 0
	return func(context.Context) (string, error) {
		if idx >= len(ips) {
			return "", errors.New("lookup sequence exhausted")
		}
		ip := ips[idx]
		idx++
		return ip, nil
	}
}

func TestWarpAcquireRunsCommandAndReturnsChangedLease(t *testing.T) {
	logPath := installFakeWarpCLI(t)
	provider := New(defaultRotateCommand, sequenceLookup("198.51.100.1", "203.0.113.10"))

	lease, err := provider.Acquire(context.Background())
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if lease.IP != "203.0.113.10" {
		t.Fatalf("Acquire() ip = %q, want 203.0.113.10", lease.IP)
	}
	if lease.DialContext != nil {
		t.Fatal("Acquire() DialContext = non-nil, want nil for TUN mode")
	}
	if lease.Close == nil {
		t.Fatal("Acquire() Close = nil, want close function")
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("lease.Close() = %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("second lease.Close() = %v", err)
	}
	if provider.Name() != "warp" {
		t.Fatalf("Name() = %q, want warp", provider.Name())
	}

	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read fake warp log: %v", err)
	}
	want := "disconnect\nregistration delete\nregistration new\nconnect\n"
	if string(logged) != want {
		t.Fatalf("warp-cli invocations = %q, want %q", string(logged), want)
	}
}

func TestWarpAcquireProxyModeReturnsDialer(t *testing.T) {
	installFakeWarpCLI(t)
	provider := NewWithProxy(defaultRotateCommand, sequenceLookup("198.51.100.1", "203.0.113.10"), "http://127.0.0.1:40000")

	lease, err := provider.Acquire(context.Background())
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if lease.IP != "203.0.113.10" {
		t.Fatalf("Acquire() ip = %q, want 203.0.113.10", lease.IP)
	}
	if lease.DialContext == nil {
		t.Fatal("Acquire() DialContext = nil, want proxy dialer")
	}
	if lease.Close == nil {
		t.Fatal("Acquire() Close = nil, want close function")
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("lease.Close() = %v", err)
	}
}

func TestWarpAcquireRejectsInvalidProxyConfiguration(t *testing.T) {
	installFakeWarpCLI(t)
	provider := NewWithProxy(defaultRotateCommand, sequenceLookup("198.51.100.1", "203.0.113.10"), "ftp://127.0.0.1:40000")
	if _, err := provider.Acquire(context.Background()); err == nil {
		t.Fatal("Acquire() error = nil, want invalid proxy error")
	}
}

func TestWarpAcquireReturnsErrIPUnchanged(t *testing.T) {
	installFakeWarpCLI(t)
	provider := New(defaultRotateCommand, sequenceLookup("198.51.100.1", "198.51.100.1"))

	_, err := provider.Acquire(context.Background())
	if !errors.Is(err, egress.ErrIPUnchanged) {
		t.Fatalf("Acquire() error = %v, want ErrIPUnchanged", err)
	}
}

func TestWarpAcquirePropagatesCommandFailure(t *testing.T) {
	installFakeWarpCLI(t)
	t.Setenv("WARP_FAKE_FAIL", "1")
	lookupCalls := 0
	provider := New(defaultRotateCommand, func(context.Context) (string, error) {
		lookupCalls++
		return "198.51.100.1", nil
	})

	_, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("Acquire() error = nil, want command failure")
	}
	if !strings.Contains(err.Error(), "fake warp failure") {
		t.Fatalf("Acquire() error = %v, want fake warp failure output", err)
	}
	if lookupCalls != 1 {
		t.Fatalf("lookup calls = %d, want 1 (stops when rotate command fails)", lookupCalls)
	}
}

func TestWarpAcquirePropagatesLookupFailure(t *testing.T) {
	installFakeWarpCLI(t)
	lookupErr := errors.New("lookup failed")
	provider := New(defaultRotateCommand, func(context.Context) (string, error) {
		return "", lookupErr
	})

	_, err := provider.Acquire(context.Background())
	if !errors.Is(err, lookupErr) {
		t.Fatalf("Acquire() error = %v, want wrapped lookup error", err)
	}
}

func TestWarpAcquireRequiresLookup(t *testing.T) {
	provider := New(defaultRotateCommand, nil)
	if _, err := provider.Acquire(context.Background()); err == nil {
		t.Fatal("Acquire() error = nil, want lookup error")
	}
}

func TestStaticProxyAcquireWithoutRotateCommand(t *testing.T) {
	proxyURL := "socks5://warp:1080"
	lookupCalls := 0
	provider := NewStaticProxy(proxyURL, func(_ context.Context, dial func(context.Context, string, string) (net.Conn, error)) (string, error) {
		lookupCalls++
		if dial == nil {
			t.Fatal("lookup dial = nil, want proxy dialer")
		}
		return " 203.0.113.10 ", nil
	})

	lease, err := provider.Acquire(context.Background())
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if lookupCalls != 1 {
		t.Fatalf("lookup calls = %d, want 1", lookupCalls)
	}
	if lease.IP != "203.0.113.10" {
		t.Fatalf("Acquire() ip = %q, want 203.0.113.10", lease.IP)
	}
	if lease.DialContext == nil {
		t.Fatal("Acquire() DialContext = nil, want proxy dialer")
	}
	if lease.Close == nil {
		t.Fatal("Acquire() Close = nil, want close function")
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("lease.Close() = %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("second lease.Close() = %v", err)
	}
	if provider.Name() != "warp" {
		t.Fatalf("Name() = %q, want warp", provider.Name())
	}

	second, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("second Acquire() error = nil, want static single-IP error")
	}
	wantErr := "static egress has a single IP; configure WARP_ROTATE_URL or use manual proxies"
	if err.Error() != wantErr {
		t.Fatalf("second Acquire() error = %q, want %q", err.Error(), wantErr)
	}
	if second.IP != "" || second.DialContext != nil || second.Close != nil {
		t.Fatalf("second Acquire() lease = %+v, want zero lease", second)
	}
	if lookupCalls != 1 {
		t.Fatalf("lookup calls after second Acquire = %d, want 1", lookupCalls)
	}
}

func TestStaticProxyFirstFailureDoesNotLockout_R13(t *testing.T) {
	lookupErr := errors.New("first lookup failed")
	lookupCalls := 0
	provider := NewStaticProxy("socks5://warp:1080", func(context.Context, func(context.Context, string, string) (net.Conn, error)) (string, error) {
		lookupCalls++
		if lookupCalls == 1 {
			return "", lookupErr
		}
		return "203.0.113.10", nil
	})

	if _, err := provider.Acquire(context.Background()); err == nil {
		t.Fatal("first Acquire() error = nil, want lookup failure")
	} else if !errors.Is(err, lookupErr) {
		t.Fatalf("first Acquire() error = %v, want wrapped lookup error", err)
	}

	lease, err := provider.Acquire(context.Background())
	if err != nil {
		t.Fatalf("second Acquire() error = %v, want success after failed first attempt", err)
	}
	if lease.IP != "203.0.113.10" {
		t.Fatalf("second Acquire() ip = %q, want 203.0.113.10", lease.IP)
	}
	if lease.Close == nil {
		t.Fatal("second Acquire() Close = nil, want close function")
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("lease.Close() = %v", err)
	}
	if lookupCalls != 2 {
		t.Fatalf("lookup calls = %d, want 2", lookupCalls)
	}
}

func TestStaticProxyAcquireRejectsInvalidProxyAndLookupErrors(t *testing.T) {
	t.Run("invalid_proxy_url", func(t *testing.T) {
		provider := NewStaticProxy("ftp://warp:1080", func(context.Context, func(context.Context, string, string) (net.Conn, error)) (string, error) {
			return "203.0.113.10", nil
		})
		if _, err := provider.Acquire(context.Background()); err == nil {
			t.Fatal("Acquire() error = nil, want invalid proxy error")
		}
	})

	t.Run("empty_proxy_url", func(t *testing.T) {
		provider := NewStaticProxy("", func(context.Context, func(context.Context, string, string) (net.Conn, error)) (string, error) {
			return "203.0.113.10", nil
		})
		if _, err := provider.Acquire(context.Background()); err == nil {
			t.Fatal("Acquire() error = nil, want empty proxy error")
		}
	})

	t.Run("lookup_failure", func(t *testing.T) {
		lookupErr := errors.New("proxy unreachable")
		provider := NewStaticProxy("socks5://warp:1080", func(context.Context, func(context.Context, string, string) (net.Conn, error)) (string, error) {
			return "", lookupErr
		})
		_, err := provider.Acquire(context.Background())
		if !errors.Is(err, lookupErr) {
			t.Fatalf("Acquire() error = %v, want wrapped lookup error", err)
		}
	})

	t.Run("empty_lookup_ip", func(t *testing.T) {
		provider := NewStaticProxy("socks5://warp:1080", func(context.Context, func(context.Context, string, string) (net.Conn, error)) (string, error) {
			return "   ", nil
		})
		if _, err := provider.Acquire(context.Background()); err == nil {
			t.Fatal("Acquire() error = nil, want empty ip error")
		}
	})
}

type observedControlRequest struct {
	method           string
	path             string
	rawQuery         string
	hasAuthorization bool
	authorization    string
}

func newControlTestServer(
	t *testing.T,
	statuses []string,
	rotateStatus int,
	rotateBody string,
) (*httptest.Server, func() []observedControlRequest) {
	t.Helper()
	if len(statuses) == 0 {
		t.Fatal("newControlTestServer requires at least one status response")
	}
	var mu sync.Mutex
	var observed []observedControlRequest
	statusIndex := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		observed = append(observed, observedControlRequest{
			method:           r.Method,
			path:             r.URL.Path,
			rawQuery:         r.URL.RawQuery,
			hasAuthorization: len(r.Header.Values("Authorization")) > 0,
			authorization:    r.Header.Get("Authorization"),
		})
		mu.Unlock()

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/_status":
			mu.Lock()
			idx := statusIndex
			if idx >= len(statuses) {
				idx = len(statuses) - 1
			} else {
				statusIndex++
			}
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(statuses[idx]))
		case r.Method == http.MethodPost && r.URL.Path == "/_rotate":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(rotateStatus)
			_, _ = w.Write([]byte(rotateBody))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, func() []observedControlRequest {
		mu.Lock()
		defer mu.Unlock()
		out := make([]observedControlRequest, len(observed))
		copy(out, observed)
		return out
	}
}

func wrapperStatusJSON(connected, rotating bool, egressIP string) string {
	egressValue := "null"
	if egressIP != "" {
		egressValue = fmt.Sprintf("%q", egressIP)
	}
	return fmt.Sprintf(
		`{"warp_connected":%t,"rotating":%t,"socks_upstream":"127.0.0.1:40000","protocol":"MASQUE","egress_ip":%s,"prefix64":"198.51.100.0/64","bad_prefixes_count":0}`,
		connected, rotating, egressValue,
	)
}

func newControlTestProvider(server *httptest.Server, token string, cooldown time.Duration) *WARPControlProvider {
	return NewControlProvider(ControlOptions{
		ProxyAddr:  "http://127.0.0.1:40001",
		RotateURL:  server.URL + "/_rotate",
		Token:      token,
		Cooldown:   cooldown,
		HTTPClient: server.Client(),
	})
}

func assertControlRequestSequence(t *testing.T, observed []observedControlRequest, want []string) {
	t.Helper()
	if len(observed) != len(want) {
		t.Fatalf("control requests = %+v, want %v", observed, want)
	}
	for i := range want {
		got := observed[i].method + " " + observed[i].path
		if got != want[i] {
			t.Fatalf("control request %d = %q, want %q (all: %+v)", i, got, want[i], observed)
		}
	}
}

func findControlRequest(t *testing.T, observed []observedControlRequest, method, path string) observedControlRequest {
	t.Helper()
	for _, req := range observed {
		if req.method == method && req.path == path {
			return req
		}
	}
	t.Fatalf("request %s %s not found in %+v", method, path, observed)
	return observedControlRequest{}
}

func TestControlProviderRotatesWithStatusVerification_R2(t *testing.T) {
	server, observed := newControlTestServer(t, []string{
		wrapperStatusJSON(true, false, "198.51.100.10"),
		wrapperStatusJSON(true, false, "203.0.113.30"),
	}, http.StatusOK, `{"ok":true,"rotated":true,"cooldown":false,"old_ip":"198.51.100.10","new_ip":"203.0.113.20"}`)
	provider := newControlTestProvider(server, "", 15*time.Second)

	if provider.Name() != "warp" {
		t.Fatalf("Name() = %q, want warp", provider.Name())
	}
	lease, err := provider.Acquire(context.Background())
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if lease.IP != "203.0.113.30" {
		t.Fatalf("Acquire() ip = %q, want post-rotate status ip 203.0.113.30", lease.IP)
	}
	if lease.DialContext == nil {
		t.Fatal("Acquire() DialContext = nil, want proxy dialer")
	}
	if lease.Close == nil {
		t.Fatal("Acquire() Close = nil, want close function")
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("lease.Close() = %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("second lease.Close() = %v", err)
	}

	requests := observed()
	assertControlRequestSequence(t, requests, []string{"GET /_status", "POST /_rotate", "GET /_status"})
	rotate := findControlRequest(t, requests, http.MethodPost, "/_rotate")
	if rotate.rawQuery != "" {
		t.Fatalf("rotate query = %q, want empty (no force=1)", rotate.rawQuery)
	}
}

func TestControlProviderCooldownReturnsRetryable_R13(t *testing.T) {
	server, observed := newControlTestServer(t, []string{
		wrapperStatusJSON(true, false, "198.51.100.10"),
	}, http.StatusOK, `{"ok":false,"rotated":false,"cooldown":true,"old_ip":"198.51.100.10","new_ip":"198.51.100.10"}`)
	provider := newControlTestProvider(server, "", 15*time.Second)

	lease, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("Acquire() error = nil, want cooldown retryable error")
	}
	var retryable *egress.RetryableError
	if !errors.As(err, &retryable) {
		t.Fatalf("Acquire() error = %T %v, want *egress.RetryableError", err, err)
	}
	if !errors.Is(err, egress.ErrCooldown) {
		t.Fatalf("Acquire() error = %v, want ErrCooldown", err)
	}
	if retryable.After != 15*time.Second {
		t.Fatalf("RetryAfter = %v, want 15s", retryable.After)
	}
	if lease.IP != "" || lease.DialContext != nil || lease.Close != nil {
		t.Fatalf("Acquire() lease = %+v, want zero lease", lease)
	}
	assertControlRequestSequence(t, observed(), []string{"GET /_status", "POST /_rotate"})
}

func TestControlProviderUnchangedReturnsRetryable_R2(t *testing.T) {
	server, observed := newControlTestServer(t, []string{
		wrapperStatusJSON(true, false, "198.51.100.10"),
		wrapperStatusJSON(true, false, "198.51.100.10"),
	}, http.StatusOK, `{"ok":true,"rotated":true,"cooldown":false,"old_ip":"198.51.100.10","new_ip":"198.51.100.10"}`)
	provider := newControlTestProvider(server, "", 15*time.Second)

	lease, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("Acquire() error = nil, want unchanged-IP retryable error")
	}
	var retryable *egress.RetryableError
	if !errors.As(err, &retryable) {
		t.Fatalf("Acquire() error = %T %v, want *egress.RetryableError", err, err)
	}
	if !errors.Is(err, egress.ErrIPUnchanged) {
		t.Fatalf("Acquire() error = %v, want ErrIPUnchanged", err)
	}
	if retryable.After != 15*time.Second {
		t.Fatalf("RetryAfter = %v, want 15s", retryable.After)
	}
	if lease.IP != "" || lease.DialContext != nil || lease.Close != nil {
		t.Fatalf("Acquire() lease = %+v, want zero lease", lease)
	}
	assertControlRequestSequence(t, observed(), []string{"GET /_status", "POST /_rotate", "GET /_status"})
}

func TestControlProviderUnauthorizedNoRetry(t *testing.T) {
	server, observed := newControlTestServer(t, []string{
		wrapperStatusJSON(true, false, "198.51.100.10"),
	}, http.StatusUnauthorized, `{"error":"unauthorized"}`)
	provider := newControlTestProvider(server, "", 15*time.Second)

	lease, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("Acquire() error = nil, want unauthorized error")
	}
	var retryable *egress.RetryableError
	if errors.As(err, &retryable) {
		t.Fatalf("Acquire() error = %v, want permanent error, not retryable", err)
	}
	if !strings.Contains(err.Error(), "WARP_ROTATE_TOKEN") {
		t.Fatalf("Acquire() error = %q, want WARP_ROTATE_TOKEN guidance", err.Error())
	}
	if lease.IP != "" || lease.DialContext != nil || lease.Close != nil {
		t.Fatalf("Acquire() lease = %+v, want zero lease", lease)
	}
	assertControlRequestSequence(t, observed(), []string{"GET /_status", "POST /_rotate"})
}

func TestControlProviderRotateFailure503(t *testing.T) {
	server, observed := newControlTestServer(t, []string{
		wrapperStatusJSON(true, false, "198.51.100.10"),
	}, http.StatusServiceUnavailable, `{"ok":false,"rotated":false,"cooldown":false,"old_ip":"198.51.100.10","new_ip":"198.51.100.10"}`)
	provider := newControlTestProvider(server, "", 15*time.Second)

	lease, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("Acquire() error = nil, want rotate failure error")
	}
	var retryable *egress.RetryableError
	if errors.As(err, &retryable) {
		t.Fatalf("Acquire() error = %v, want permanent error, not retryable", err)
	}
	if !strings.Contains(err.Error(), "503") {
		t.Fatalf("Acquire() error = %q, want status 503 summary", err.Error())
	}
	if lease.IP != "" || lease.DialContext != nil || lease.Close != nil {
		t.Fatalf("Acquire() lease = %+v, want zero lease", lease)
	}
	assertControlRequestSequence(t, observed(), []string{"GET /_status", "POST /_rotate"})
}

func TestControlProviderStatusNotReady(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "warp_disconnected", body: wrapperStatusJSON(false, false, "198.51.100.10")},
		{name: "rotating", body: wrapperStatusJSON(true, true, "198.51.100.10")},
		{name: "null_ip", body: wrapperStatusJSON(true, false, "")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, observed := newControlTestServer(t, []string{tc.body}, http.StatusOK, `{"ok":true,"rotated":true,"cooldown":false}`)
			provider := newControlTestProvider(server, "", 15*time.Second)

			_, err := provider.Acquire(context.Background())
			if err == nil {
				t.Fatal("Acquire() error = nil, want status-not-ready retryable error")
			}
			var retryable *egress.RetryableError
			if !errors.As(err, &retryable) {
				t.Fatalf("Acquire() error = %T %v, want *egress.RetryableError", err, err)
			}
			if !errors.Is(err, errStatusNotReady) {
				t.Fatalf("Acquire() error = %v, want errStatusNotReady", err)
			}
			if retryable.After != time.Second {
				t.Fatalf("RetryAfter = %v, want 1s", retryable.After)
			}
			assertControlRequestSequence(t, observed(), []string{"GET /_status"})
		})
	}
}

func TestControlProviderPostRotateStatusNotReady(t *testing.T) {
	server, observed := newControlTestServer(t, []string{
		wrapperStatusJSON(true, false, "198.51.100.10"),
		wrapperStatusJSON(true, true, "203.0.113.20"),
	}, http.StatusOK, `{"ok":true,"rotated":true,"cooldown":false,"old_ip":"198.51.100.10","new_ip":"203.0.113.20"}`)
	provider := newControlTestProvider(server, "", 15*time.Second)

	_, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("Acquire() error = nil, want post-rotate status retryable error")
	}
	var retryable *egress.RetryableError
	if !errors.As(err, &retryable) {
		t.Fatalf("Acquire() error = %T %v, want *egress.RetryableError", err, err)
	}
	if !errors.Is(err, errStatusNotReady) {
		t.Fatalf("Acquire() error = %v, want errStatusNotReady", err)
	}
	if retryable.After != time.Second {
		t.Fatalf("RetryAfter = %v, want 1s", retryable.After)
	}
	assertControlRequestSequence(t, observed(), []string{"GET /_status", "POST /_rotate", "GET /_status"})
}

func TestControlProviderInvalidStatusPermanent(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "non_200", status: http.StatusInternalServerError, body: "unavailable"},
		{name: "invalid_json", status: http.StatusOK, body: "{not-json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/_status" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)
			provider := newControlTestProvider(server, "", 15*time.Second)

			_, err := provider.Acquire(context.Background())
			if err == nil {
				t.Fatal("Acquire() error = nil, want permanent status error")
			}
			var retryable *egress.RetryableError
			if errors.As(err, &retryable) {
				t.Fatalf("Acquire() error = %v, want permanent error, not retryable", err)
			}
		})
	}
}

func TestControlProviderUsesWrapperOnly_R14(t *testing.T) {
	server, observed := newControlTestServer(t, []string{
		wrapperStatusJSON(true, false, "198.51.100.10"),
		wrapperStatusJSON(true, false, "203.0.113.20"),
	}, http.StatusOK, `{"ok":true,"rotated":true,"cooldown":false,"old_ip":"198.51.100.10","new_ip":"203.0.113.20"}`)
	provider := newControlTestProvider(server, "", 15*time.Second)

	if _, err := provider.Acquire(context.Background()); err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	requests := observed()
	assertControlRequestSequence(t, requests, []string{"GET /_status", "POST /_rotate", "GET /_status"})
	for _, req := range requests {
		if req.path != "/_status" && req.path != "/_rotate" {
			t.Fatalf("unexpected wrapper request path %q; only status/rotate allowed", req.path)
		}
	}
}

func TestControlProviderTokenHeader(t *testing.T) {
	cases := []struct {
		name          string
		token         string
		wantPresent   bool
		wantAuthValue string
	}{
		{name: "token_set", token: "secret-token", wantPresent: true, wantAuthValue: "Bearer secret-token"},
		{name: "token_empty", token: "", wantPresent: false, wantAuthValue: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, observed := newControlTestServer(t, []string{
				wrapperStatusJSON(true, false, "198.51.100.10"),
				wrapperStatusJSON(true, false, "203.0.113.20"),
			}, http.StatusOK, `{"ok":true,"rotated":true,"cooldown":false,"old_ip":"198.51.100.10","new_ip":"203.0.113.20"}`)
			provider := newControlTestProvider(server, tc.token, 15*time.Second)

			if _, err := provider.Acquire(context.Background()); err != nil {
				t.Fatalf("Acquire() error = %v", err)
			}
			rotate := findControlRequest(t, observed(), http.MethodPost, "/_rotate")
			if rotate.hasAuthorization != tc.wantPresent {
				t.Fatalf("rotate Authorization present = %t, want %t", rotate.hasAuthorization, tc.wantPresent)
			}
			if rotate.authorization != tc.wantAuthValue {
				t.Fatalf("rotate Authorization = %q, want %q", rotate.authorization, tc.wantAuthValue)
			}
		})
	}
}

func TestControlProviderRejectsInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts ControlOptions
	}{
		{
			name: "non_http_proxy",
			opts: ControlOptions{
				ProxyAddr: "socks5://warp:1080",
				RotateURL: "http://127.0.0.1:40001/_rotate",
				Cooldown:  time.Second,
			},
		},
		{
			name: "empty_proxy",
			opts: ControlOptions{
				RotateURL: "http://127.0.0.1:40001/_rotate",
				Cooldown:  time.Second,
			},
		},
		{
			name: "invalid_rotate_url",
			opts: ControlOptions{
				ProxyAddr: "http://127.0.0.1:40001",
				RotateURL: "ftp://127.0.0.1/_rotate",
				Cooldown:  time.Second,
			},
		},
		{
			name: "empty_rotate_url",
			opts: ControlOptions{
				ProxyAddr: "http://127.0.0.1:40001",
				Cooldown:  time.Second,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider := NewControlProvider(tc.opts)
			_, err := provider.Acquire(context.Background())
			if err == nil {
				t.Fatal("Acquire() error = nil, want option validation error")
			}
			var retryable *egress.RetryableError
			if errors.As(err, &retryable) {
				t.Fatalf("Acquire() error = %v, want permanent option validation error", err)
			}
		})
	}
}

type fakeTraceProxy struct {
	server *httptest.Server
	mu     sync.Mutex
	lines  []string
}

func newFakeTraceProxy(t *testing.T, status int, body string) *fakeTraceProxy {
	t.Helper()
	proxy := &fakeTraceProxy{}
	proxy.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "connect required", http.StatusMethodNotAllowed)
			return
		}
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "hijack unsupported", http.StatusInternalServerError)
			return
		}
		conn, rw, err := hijacker.Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if _, err := rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		if err := rw.Flush(); err != nil {
			return
		}
		reqLine, err := rw.ReadString('\n')
		if err != nil {
			return
		}
		for {
			line, err := rw.ReadString('\n')
			if err != nil {
				return
			}
			if line == "\r\n" || line == "\n" {
				break
			}
		}
		proxy.mu.Lock()
		proxy.lines = append(proxy.lines, strings.TrimSpace(reqLine))
		proxy.mu.Unlock()
		_, _ = fmt.Fprintf(rw, "HTTP/1.1 %d %s\r\nContent-Type: text/plain\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
			status, http.StatusText(status), len(body), body)
		_ = rw.Flush()
	}))
	t.Cleanup(proxy.server.Close)
	return proxy
}

func (p *fakeTraceProxy) requestLines() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.lines...)
}

func newTraceTestProvider(
	server *httptest.Server,
	proxyURL string,
	traceURL string,
	callback func(string),
) *WARPControlProvider {
	return NewControlProvider(ControlOptions{
		ProxyAddr:       proxyURL,
		RotateURL:       server.URL + "/_rotate",
		Cooldown:        15 * time.Second,
		HTTPClient:      server.Client(),
		VerifyTrace:     true,
		TraceURL:        traceURL,
		OnTraceVerified: callback,
	})
}

func TestTraceVerifyOK_A3(t *testing.T) {
	server, observed := newControlTestServer(t, []string{
		wrapperStatusJSON(true, false, "198.51.100.10"),
		wrapperStatusJSON(true, false, "203.0.113.20"),
	}, http.StatusOK, `{"ok":true,"rotated":true,"cooldown":false,"old_ip":"198.51.100.10","new_ip":"203.0.113.20"}`)
	traceProxy := newFakeTraceProxy(t, http.StatusOK, "fl=1\nh=www.cloudflare.com\nip=203.0.113.20\nts=1\nwarp=on\n")
	var callbackCalls int
	var callbackIP string
	provider := newTraceTestProvider(server, traceProxy.server.URL,
		"http://trace.test/cdn-cgi/trace", func(ip string) {
			callbackCalls++
			callbackIP = ip
		})

	lease, err := provider.Acquire(context.Background())
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if lease.IP != "203.0.113.20" {
		t.Fatalf("Acquire() ip = %q, want 203.0.113.20", lease.IP)
	}
	if !lease.TraceChecked || !lease.TraceVerified {
		t.Fatalf("lease trace flags = checked %t verified %t, want both true", lease.TraceChecked, lease.TraceVerified)
	}
	if lease.DialContext == nil || lease.Close == nil {
		t.Fatalf("lease dialer/close = %v/%v, want non-nil", lease.DialContext != nil, lease.Close != nil)
	}
	if callbackCalls != 1 || callbackIP != "203.0.113.20" {
		t.Fatalf("trace callback = calls %d ip %q, want 1 and 203.0.113.20", callbackCalls, callbackIP)
	}
	lines := traceProxy.requestLines()
	if len(lines) != 1 || lines[0] != "GET /cdn-cgi/trace HTTP/1.1" {
		t.Fatalf("trace lease requests = %v, want GET /cdn-cgi/trace through lease dialer", lines)
	}
	assertControlRequestSequence(t, observed(), []string{"GET /_status", "POST /_rotate", "GET /_status"})
}

func TestTraceVerifyNoWarp_A3(t *testing.T) {
	server, observed := newControlTestServer(t, []string{
		wrapperStatusJSON(true, false, "198.51.100.10"),
		wrapperStatusJSON(true, false, "203.0.113.20"),
	}, http.StatusOK, `{"ok":true,"rotated":true,"cooldown":false,"old_ip":"198.51.100.10","new_ip":"203.0.113.20"}`)
	traceProxy := newFakeTraceProxy(t, http.StatusOK, "fl=1\nip=203.0.113.20\nwarp=off\n")
	var callbackCalls int
	provider := newTraceTestProvider(server, traceProxy.server.URL,
		"http://trace.test/cdn-cgi/trace", func(string) { callbackCalls++ })

	lease, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("Acquire() error = nil, want trace verification failure")
	}
	if !errors.Is(err, egress.ErrTraceVerificationFailed) {
		t.Fatalf("Acquire() error = %v, want ErrTraceVerificationFailed", err)
	}
	var retryable *egress.RetryableError
	if !errors.As(err, &retryable) {
		t.Fatalf("Acquire() error = %T %v, want *egress.RetryableError", err, err)
	}
	if retryable.After != 15*time.Second {
		t.Fatalf("RetryAfter = %v, want 15s", retryable.After)
	}
	if lease.IP != "" || lease.DialContext != nil || lease.Close != nil || lease.TraceChecked || lease.TraceVerified {
		t.Fatalf("Acquire() lease = %+v, want zero lease", lease)
	}
	if callbackCalls != 0 {
		t.Fatalf("trace callback calls = %d, want 0", callbackCalls)
	}
	assertControlRequestSequence(t, observed(), []string{"GET /_status", "POST /_rotate", "GET /_status"})
}

func TestTraceVerifySameIP_A3(t *testing.T) {
	server, observed := newControlTestServer(t, []string{
		wrapperStatusJSON(true, false, "198.51.100.10"),
		wrapperStatusJSON(true, false, "203.0.113.20"),
	}, http.StatusOK, `{"ok":true,"rotated":true,"cooldown":false,"old_ip":"198.51.100.10","new_ip":"203.0.113.20"}`)
	traceProxy := newFakeTraceProxy(t, http.StatusOK, "fl=1\nip=198.51.100.10\nwarp=on\n")
	var callbackCalls int
	provider := newTraceTestProvider(server, traceProxy.server.URL,
		"http://trace.test/cdn-cgi/trace", func(string) { callbackCalls++ })

	lease, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("Acquire() error = nil, want trace verification failure")
	}
	if !errors.Is(err, egress.ErrTraceVerificationFailed) {
		t.Fatalf("Acquire() error = %v, want ErrTraceVerificationFailed", err)
	}
	var retryable *egress.RetryableError
	if !errors.As(err, &retryable) {
		t.Fatalf("Acquire() error = %T %v, want *egress.RetryableError", err, err)
	}
	if lease.IP != "" || lease.DialContext != nil || lease.Close != nil || lease.TraceChecked || lease.TraceVerified {
		t.Fatalf("Acquire() lease = %+v, want zero lease", lease)
	}
	if callbackCalls != 0 {
		t.Fatalf("trace callback calls = %d, want 0", callbackCalls)
	}
	assertControlRequestSequence(t, observed(), []string{"GET /_status", "POST /_rotate", "GET /_status"})
}

func newTimeoutControlProvider(server *httptest.Server, timeout, cooldown time.Duration) *WARPControlProvider {
	return NewControlProvider(ControlOptions{
		ProxyAddr:  "http://127.0.0.1:40001",
		RotateURL:  server.URL + "/_rotate",
		Cooldown:   cooldown,
		HTTPClient: &http.Client{Timeout: timeout},
	})
}

func hangUntilRequestContextDone(r *http.Request) {
	select {
	case <-r.Context().Done():
	case <-time.After(500 * time.Millisecond):
	}
}

func TestControlProviderDefaultHTTPTimeout(t *testing.T) {
	provider := NewControlProvider(ControlOptions{
		ProxyAddr: "http://127.0.0.1:40001",
		RotateURL: "http://127.0.0.1:40001/_rotate",
	})
	if provider.client == nil {
		t.Fatal("provider.client = nil, want default client")
	}
	if provider.client.Timeout != 60*time.Second {
		t.Fatalf("default control client timeout = %v, want 60s", provider.client.Timeout)
	}
}

func TestControlProviderStatusTimeoutRetryable_R13(t *testing.T) {
	started := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		hangUntilRequestContextDone(r)
	}))
	t.Cleanup(server.Close)
	provider := newTimeoutControlProvider(server, 25*time.Millisecond, 15*time.Second)

	lease, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("Acquire() error = nil, want retryable control status timeout")
	}
	var retryable *egress.RetryableError
	if !errors.As(err, &retryable) {
		t.Fatalf("Acquire() error = %T %v, want *egress.RetryableError", err, err)
	}
	if retryable.After != 15*time.Second {
		t.Fatalf("RetryAfter = %v, want 15s", retryable.After)
	}
	if !strings.Contains(err.Error(), "control status request") {
		t.Fatalf("Acquire() error = %q, want control status request context", err.Error())
	}
	if lease.IP != "" || lease.DialContext != nil || lease.Close != nil {
		t.Fatalf("Acquire() lease = %+v, want zero lease", lease)
	}
	select {
	case <-started:
	default:
		t.Fatal("slow status handler was not called")
	}
}

func TestControlProviderRotateTimeoutRetryable_R13(t *testing.T) {
	var mu sync.Mutex
	statusCalls, rotateCalls := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/_status":
			mu.Lock()
			statusCalls++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(wrapperStatusJSON(true, false, "198.51.100.10")))
		case r.Method == http.MethodPost && r.URL.Path == "/_rotate":
			mu.Lock()
			rotateCalls++
			mu.Unlock()
			hangUntilRequestContextDone(r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	provider := newTimeoutControlProvider(server, 25*time.Millisecond, 15*time.Second)

	lease, err := provider.Acquire(context.Background())
	if err == nil {
		t.Fatal("Acquire() error = nil, want retryable control rotate timeout")
	}
	var retryable *egress.RetryableError
	if !errors.As(err, &retryable) {
		t.Fatalf("Acquire() error = %T %v, want *egress.RetryableError", err, err)
	}
	if retryable.After != 15*time.Second {
		t.Fatalf("RetryAfter = %v, want 15s", retryable.After)
	}
	if !strings.Contains(err.Error(), "control rotate request") {
		t.Fatalf("Acquire() error = %q, want control rotate request context", err.Error())
	}
	if lease.IP != "" || lease.DialContext != nil || lease.Close != nil {
		t.Fatalf("Acquire() lease = %+v, want zero lease", lease)
	}
	mu.Lock()
	gotStatusCalls, gotRotateCalls := statusCalls, rotateCalls
	mu.Unlock()
	if gotStatusCalls != 1 || gotRotateCalls != 1 {
		t.Fatalf("control calls status=%d rotate=%d, want 1 and 1 (no post-timeout status)", gotStatusCalls, gotRotateCalls)
	}
}

func TestControlProviderParentContextCancellationNotRetryable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hangUntilRequestContextDone(r)
	}))
	t.Cleanup(server.Close)
	provider := newTimeoutControlProvider(server, time.Second, 15*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cases := []struct {
		name string
		call func() error
	}{
		{
			name: "status",
			call: func() error {
				_, err := provider.status(ctx)
				return err
			},
		},
		{
			name: "rotate",
			call: func() error {
				return provider.rotate(ctx)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatal("error = nil, want parent context cancellation error")
			}
			var retryable *egress.RetryableError
			if errors.As(err, &retryable) {
				t.Fatalf("error = %T %v, want non-retryable parent context cancellation", err, err)
			}
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want wrapped context.Canceled", err)
			}
		})
	}
}

func TestControlProviderHealth_A5(t *testing.T) {
	cases := []struct {
		name   string
		status string
		want   bool
	}{
		{name: "healthy", status: wrapperStatusJSON(true, false, "203.0.113.5"), want: true},
		{name: "not connected", status: wrapperStatusJSON(false, false, "203.0.113.5"), want: false},
		{name: "rotating", status: wrapperStatusJSON(true, true, "203.0.113.5"), want: false},
		{name: "missing ip", status: wrapperStatusJSON(true, false, ""), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, observed := newControlTestServer(t, []string{tc.status}, http.StatusOK, `{}`)
			provider := newControlTestProvider(server, "", 15*time.Second)
			if got := provider.Health(context.Background()); got != tc.want {
				t.Fatalf("Health() = %t, want %t", got, tc.want)
			}
			assertControlRequestSequence(t, observed(), []string{"GET /_status"})
		})
	}
	invalid := NewControlProvider(ControlOptions{})
	if invalid.Health(context.Background()) {
		t.Fatal("Health() = true for invalid control provider, want false")
	}
}

func TestStaticProxyProviderHealth_A5(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	provider := NewStaticProxy("socks5://"+listener.Addr().String(), func(context.Context, func(context.Context, string, string) (net.Conn, error)) (string, error) {
		return "203.0.113.5", nil
	})
	if !provider.Health(context.Background()) {
		t.Fatal("Health() = false for listening static proxy, want true")
	}
	if err := listener.Close(); err != nil {
		t.Fatalf("listener.Close() error = %v", err)
	}
	if provider.Health(context.Background()) {
		t.Fatal("Health() = true for closed static proxy, want false")
	}
	invalid := NewStaticProxy("", nil)
	if invalid.Health(context.Background()) {
		t.Fatal("Health() = true for empty static proxy, want false")
	}
}

func TestWarpCLIProviderHealth_A5(t *testing.T) {
	provider := New("echo rotate", func(context.Context) (string, error) { return "203.0.113.5", nil })
	if !provider.Health(context.Background()) {
		t.Fatal("Health() = false for configured CLI provider, want true")
	}
	if New("", nil).Health(context.Background()) {
		t.Fatal("Health() = true for unconfigured CLI provider, want false")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if provider.Health(ctx) {
		t.Fatal("Health() = true with canceled context, want false")
	}
}
