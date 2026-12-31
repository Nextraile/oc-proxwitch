package warp

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	lookupCalled := false
	provider := NewStaticProxy(proxyURL, func(_ context.Context, dial func(context.Context, string, string) (net.Conn, error)) (string, error) {
		lookupCalled = true
		if dial == nil {
			t.Fatal("lookup dial = nil, want proxy dialer")
		}
		return " 203.0.113.10 ", nil
	})

	lease, err := provider.Acquire(context.Background())
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if !lookupCalled {
		t.Fatal("lookup was not called")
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
	if err != nil {
		t.Fatalf("second Acquire() error = %v", err)
	}
	defer func() { _ = second.Close() }()
	if second.IP != "203.0.113.10" {
		t.Fatalf("second Acquire() ip = %q, want same static ip", second.IP)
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
