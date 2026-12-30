package manual

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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

func TestManualObtainRoundRobin(t *testing.T) {
	path := writeProxyFile(t, `
http://proxy1.example:8080

  socks5://proxy2.example:1080
http://proxy3.example:3128
`)
	provider := New(path)
	ctx := context.Background()

	if provider.Name() != "manual" {
		t.Fatalf("Name() = %q, want manual", provider.Name())
	}
	want := []string{
		"http://proxy1.example:8080",
		"socks5://proxy2.example:1080",
		"http://proxy3.example:3128",
		"http://proxy1.example:8080",
		"socks5://proxy2.example:1080",
	}
	for i, expected := range want {
		got, err := provider.Obtain(ctx)
		if err != nil {
			t.Fatalf("Obtain() call %d error = %v", i+1, err)
		}
		if got != expected {
			t.Errorf("Obtain() call %d = %q, want %q", i+1, got, expected)
		}
	}
}

func TestManualObtainMissingFile(t *testing.T) {
	provider := New(filepath.Join(t.TempDir(), "missing.txt"))
	if _, err := provider.Obtain(context.Background()); err == nil {
		t.Fatal("Obtain() error = nil, want missing file error")
	}
}

func TestManualObtainEmptyFile(t *testing.T) {
	path := writeProxyFile(t, "\n# comment only\n   \n")
	provider := New(path)
	_, err := provider.Obtain(context.Background())
	if !errors.Is(err, egress.ErrNoProxies) {
		t.Fatalf("Obtain() error = %v, want ErrNoProxies", err)
	}
}

func TestManualObtainInvalidProxyLine(t *testing.T) {
	path := writeProxyFile(t, "not-a-proxy\n")
	provider := New(path)
	if _, err := provider.Obtain(context.Background()); err == nil {
		t.Fatal("Obtain() error = nil, want invalid proxy error")
	}
}

func TestManualObtainRespectsCanceledContext(t *testing.T) {
	path := writeProxyFile(t, "http://proxy.example:8080\n")
	provider := New(path)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := provider.Obtain(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Obtain() error = %v, want context.Canceled", err)
	}
}
