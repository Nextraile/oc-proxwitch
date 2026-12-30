package warp

import (
	"context"
	"errors"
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

func TestWarpObtainRunsCommandAndReturnsChangedIP(t *testing.T) {
	logPath := installFakeWarpCLI(t)
	provider := New(defaultRotateCommand, sequenceLookup("198.51.100.1", "203.0.113.10"))

	ip, err := provider.Obtain(context.Background())
	if err != nil {
		t.Fatalf("Obtain() error = %v", err)
	}
	if ip != "203.0.113.10" {
		t.Fatalf("Obtain() ip = %q, want 203.0.113.10", ip)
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

func TestWarpObtainReturnsErrIPUnchanged(t *testing.T) {
	installFakeWarpCLI(t)
	provider := New(defaultRotateCommand, sequenceLookup("198.51.100.1", "198.51.100.1"))

	_, err := provider.Obtain(context.Background())
	if !errors.Is(err, egress.ErrIPUnchanged) {
		t.Fatalf("Obtain() error = %v, want ErrIPUnchanged", err)
	}
}

func TestWarpObtainPropagatesCommandFailure(t *testing.T) {
	installFakeWarpCLI(t)
	t.Setenv("WARP_FAKE_FAIL", "1")
	lookupCalls := 0
	provider := New(defaultRotateCommand, func(context.Context) (string, error) {
		lookupCalls++
		return "198.51.100.1", nil
	})

	_, err := provider.Obtain(context.Background())
	if err == nil {
		t.Fatal("Obtain() error = nil, want command failure")
	}
	if !strings.Contains(err.Error(), "fake warp failure") {
		t.Fatalf("Obtain() error = %v, want fake warp failure output", err)
	}
	if lookupCalls != 1 {
		t.Fatalf("lookup calls = %d, want 1 (no lookup after failed rotate)", lookupCalls)
	}
}

func TestWarpObtainPropagatesLookupFailure(t *testing.T) {
	installFakeWarpCLI(t)
	lookupErr := errors.New("lookup failed")
	provider := New(defaultRotateCommand, func(context.Context) (string, error) {
		return "", lookupErr
	})

	_, err := provider.Obtain(context.Background())
	if !errors.Is(err, lookupErr) {
		t.Fatalf("Obtain() error = %v, want wrapped lookup error", err)
	}
}

func TestWarpObtainRequiresLookup(t *testing.T) {
	provider := New(defaultRotateCommand, nil)
	if _, err := provider.Obtain(context.Background()); err == nil {
		t.Fatal("Obtain() error = nil, want lookup error")
	}
}
