package manual

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"rotator/backend/internal/egress"
)

func writeProxyFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "proxies.txt")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write proxy file: %v", err)
	}
	return path
}

func incrementingLookup(calls *int32) ExitIPLookup {
	return func(_ context.Context, dial func(context.Context, string, string) (net.Conn, error)) (string, error) {
		if dial == nil {
			return "", errors.New("dial context is nil")
		}
		n := atomic.AddInt32(calls, 1)
		switch n {
		case 1:
			return "198.51.100.1", nil
		case 2:
			return "198.51.100.2", nil
		default:
			return "198.51.100.3", nil
		}
	}
}

func TestManualAcquireRoundRobinCachesExitIP(t *testing.T) {
	path := writeProxyFile(t, `
http://proxy1.example:8080

  socks5://proxy2.example:1080
http://proxy3.example:3128
`)
	var lookupCalls int32
	provider := NewWithLookup(path, incrementingLookup(&lookupCalls))
	ctx := context.Background()

	if provider.Name() != "manual" {
		t.Fatalf("Name() = %q, want manual", provider.Name())
	}
	want := []string{
		"198.51.100.1",
		"198.51.100.2",
		"198.51.100.3",
		"198.51.100.1",
		"198.51.100.2",
	}
	for i, expected := range want {
		lease, err := provider.Acquire(ctx)
		if err != nil {
			t.Fatalf("Acquire() call %d error = %v", i+1, err)
		}
		if lease.IP != expected {
			t.Errorf("Acquire() call %d ip = %q, want %q", i+1, lease.IP, expected)
		}
		if lease.DialContext == nil {
			t.Errorf("Acquire() call %d DialContext = nil, want proxy dialer", i+1)
		}
		if lease.Close == nil {
			t.Errorf("Acquire() call %d Close = nil, want close function", i+1)
		}
		if err := lease.Close(); err != nil {
			t.Errorf("Acquire() call %d Close() = %v", i+1, err)
		}
		if err := lease.Close(); err != nil {
			t.Errorf("Acquire() call %d second Close() = %v", i+1, err)
		}
	}
	if got := atomic.LoadInt32(&lookupCalls); got != 3 {
		t.Fatalf("lookup calls = %d, want 3 (one per proxy, cached afterwards)", got)
	}
}

func TestManualAcquireMissingFile(t *testing.T) {
	provider := NewWithLookup(filepath.Join(t.TempDir(), "missing.txt"), incrementingLookup(new(int32)))
	if _, err := provider.Acquire(context.Background()); err == nil {
		t.Fatal("Acquire() error = nil, want missing file error")
	}
}

func TestManualAcquireEmptyFile(t *testing.T) {
	path := writeProxyFile(t, "\n# comment only\n   \n")
	provider := NewWithLookup(path, incrementingLookup(new(int32)))
	_, err := provider.Acquire(context.Background())
	if !errors.Is(err, egress.ErrNoProxies) {
		t.Fatalf("Acquire() error = %v, want ErrNoProxies", err)
	}
}

func TestManualAcquireInvalidProxyLine(t *testing.T) {
	path := writeProxyFile(t, "not-a-proxy\n")
	provider := NewWithLookup(path, incrementingLookup(new(int32)))
	if _, err := provider.Acquire(context.Background()); err == nil {
		t.Fatal("Acquire() error = nil, want invalid proxy error")
	}
}

func TestManualAcquireRespectsCanceledContext(t *testing.T) {
	path := writeProxyFile(t, "http://proxy.example:8080\n")
	provider := NewWithLookup(path, incrementingLookup(new(int32)))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := provider.Acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Acquire() error = %v, want context.Canceled", err)
	}
}

func TestManualAcquireLookupErrorNotCached(t *testing.T) {
	path := writeProxyFile(t, "http://proxy.example:8080\n")
	lookupErr := errors.New("exit check failed")
	calls := 0
	provider := NewWithLookup(path, func(context.Context, func(context.Context, string, string) (net.Conn, error)) (string, error) {
		calls++
		if calls == 1 {
			return "", lookupErr
		}
		return "198.51.100.9", nil
	})
	if _, err := provider.Acquire(context.Background()); !errors.Is(err, lookupErr) {
		t.Fatalf("Acquire() error = %v, want lookup error", err)
	}
	lease, err := provider.Acquire(context.Background())
	if err != nil {
		t.Fatalf("second Acquire() error = %v", err)
	}
	if lease.IP != "198.51.100.9" {
		t.Fatalf("second Acquire() ip = %q, want 198.51.100.9", lease.IP)
	}
	if calls != 2 {
		t.Fatalf("lookup calls = %d, want 2", calls)
	}
}

func TestManualHealth_A5(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	path := writeProxyFile(t, "http://"+listener.Addr().String()+"\n")
	provider := NewWithLookup(path, incrementingLookup(new(int32)))
	if !provider.Health(context.Background()) {
		t.Fatal("Health() = false, want true for listening proxy")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if provider.Health(ctx) {
		t.Fatal("Health() = true with canceled context, want false")
	}
	if err := listener.Close(); err != nil {
		t.Fatalf("listener.Close() error = %v", err)
	}
	if provider.Health(context.Background()) {
		t.Fatal("Health() = true for closed proxy listener, want false")
	}
	missing := NewWithLookup(filepath.Join(t.TempDir(), "missing.txt"), incrementingLookup(new(int32)))
	if missing.Health(context.Background()) {
		t.Fatal("Health() = true for missing proxy file, want false")
	}
}
