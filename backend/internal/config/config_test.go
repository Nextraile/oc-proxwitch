package config

import (
	"testing"
	"time"
)

var configEnvKeys = []string{
	"ROTATOR_PORT",
	"ROTATOR_DB_PATH",
	"LOG_LEVEL",
	"EGRESS_SOURCE",
	"WARP_ROTATE_COMMAND",
	"MANUAL_PROXY_FILE",
	"ROTATION_MAX_ATTEMPTS",
	"ROTATION_MIN_INTERVAL_MS",
	"ROTATION_WAIT_MAX_MS",
	"TIMEOUT_RETRY_MAX",
	"TIMEOUT_BACKOFF_BASE_MS",
	"TIMEOUT_BACKOFF_MAX_MS",
	"TTL_QUOTA_EXCEEDED",
	"TTL_CONNECTION_FAILED",
	"TTL_TLS_FAILED",
	"TTL_TIMEOUT",
	"TTL_MANUAL",
	"CORS_ALLOWED_ORIGINS",
	"BURN_PURGE_INTERVAL_SECONDS",
}

func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, key := range configEnvKeys {
		t.Setenv(key, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearConfigEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Port != 8787 {
		t.Errorf("Port = %d, want 8787", cfg.Port)
	}
	if cfg.DBPath != "./data/rotator.db" {
		t.Errorf("DBPath = %q, want %q", cfg.DBPath, "./data/rotator.db")
	}
	if cfg.LogLevel != LogLevelInfo {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, LogLevelInfo)
	}
	if cfg.EgressSource != EgressSourceWarp {
		t.Errorf("EgressSource = %q, want %q", cfg.EgressSource, EgressSourceWarp)
	}
	if cfg.WarpRotateCommand != "warp-cli disconnect && warp-cli registration delete && warp-cli registration new && warp-cli connect" {
		t.Errorf("WarpRotateCommand = %q", cfg.WarpRotateCommand)
	}
	if cfg.ManualProxyFile != "./data/proxies.txt" {
		t.Errorf("ManualProxyFile = %q, want %q", cfg.ManualProxyFile, "./data/proxies.txt")
	}
	if cfg.RotationMaxAttempts != 5 {
		t.Errorf("RotationMaxAttempts = %d, want 5", cfg.RotationMaxAttempts)
	}
	if cfg.RotationMinInterval != 3*time.Second {
		t.Errorf("RotationMinInterval = %v, want 3s", cfg.RotationMinInterval)
	}
	if cfg.RotationWaitMax != 15*time.Second {
		t.Errorf("RotationWaitMax = %v, want 15s", cfg.RotationWaitMax)
	}
	if cfg.TimeoutRetryMax != 3 {
		t.Errorf("TimeoutRetryMax = %d, want 3", cfg.TimeoutRetryMax)
	}
	if cfg.TimeoutBackoffBase != time.Second {
		t.Errorf("TimeoutBackoffBase = %v, want 1s", cfg.TimeoutBackoffBase)
	}
	if cfg.TimeoutBackoffMax != 8*time.Second {
		t.Errorf("TimeoutBackoffMax = %v, want 8s", cfg.TimeoutBackoffMax)
	}
	if cfg.TTLQuotaExceeded != 24*time.Hour {
		t.Errorf("TTLQuotaExceeded = %v, want 24h", cfg.TTLQuotaExceeded)
	}
	if cfg.TTLConnectionFailed != 10*time.Minute {
		t.Errorf("TTLConnectionFailed = %v, want 10m", cfg.TTLConnectionFailed)
	}
	if cfg.TTLTLSFailed != 10*time.Minute {
		t.Errorf("TTLTLSFailed = %v, want 10m", cfg.TTLTLSFailed)
	}
	if cfg.TTLTimeout != 2*time.Minute {
		t.Errorf("TTLTimeout = %v, want 2m", cfg.TTLTimeout)
	}
	if cfg.TTLManual != 24*time.Hour {
		t.Errorf("TTLManual = %v, want 24h", cfg.TTLManual)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:5173" {
		t.Errorf("CORSAllowedOrigins = %v, want [http://localhost:5173]", cfg.CORSAllowedOrigins)
	}
	if cfg.BurnPurgeInterval != 60*time.Second {
		t.Errorf("BurnPurgeInterval = %v, want 60s", cfg.BurnPurgeInterval)
	}
}

func TestLoadOverrides(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("ROTATOR_PORT", "9999")
	t.Setenv("ROTATOR_DB_PATH", "/tmp/rotator-test.db")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("EGRESS_SOURCE", "manual")
	t.Setenv("WARP_ROTATE_COMMAND", "custom-rotate")
	t.Setenv("MANUAL_PROXY_FILE", "/tmp/proxies.txt")
	t.Setenv("ROTATION_MAX_ATTEMPTS", "7")
	t.Setenv("ROTATION_MIN_INTERVAL_MS", "250")
	t.Setenv("ROTATION_WAIT_MAX_MS", "2500")
	t.Setenv("TIMEOUT_RETRY_MAX", "4")
	t.Setenv("TIMEOUT_BACKOFF_BASE_MS", "200")
	t.Setenv("TIMEOUT_BACKOFF_MAX_MS", "1600")
	t.Setenv("TTL_QUOTA_EXCEEDED", "10")
	t.Setenv("TTL_CONNECTION_FAILED", "20")
	t.Setenv("TTL_TLS_FAILED", "30")
	t.Setenv("TTL_TIMEOUT", "40")
	t.Setenv("TTL_MANUAL", "50")
	t.Setenv("CORS_ALLOWED_ORIGINS", " http://localhost:5173 , https://example.test ")
	t.Setenv("BURN_PURGE_INTERVAL_SECONDS", "15")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Port != 9999 {
		t.Errorf("Port = %d, want 9999", cfg.Port)
	}
	if cfg.DBPath != "/tmp/rotator-test.db" {
		t.Errorf("DBPath = %q", cfg.DBPath)
	}
	if cfg.LogLevel != LogLevelDebug {
		t.Errorf("LogLevel = %q", cfg.LogLevel)
	}
	if cfg.EgressSource != EgressSourceManual {
		t.Errorf("EgressSource = %q", cfg.EgressSource)
	}
	if cfg.WarpRotateCommand != "custom-rotate" {
		t.Errorf("WarpRotateCommand = %q", cfg.WarpRotateCommand)
	}
	if cfg.ManualProxyFile != "/tmp/proxies.txt" {
		t.Errorf("ManualProxyFile = %q", cfg.ManualProxyFile)
	}
	if cfg.RotationMaxAttempts != 7 {
		t.Errorf("RotationMaxAttempts = %d", cfg.RotationMaxAttempts)
	}
	if cfg.RotationMinInterval != 250*time.Millisecond {
		t.Errorf("RotationMinInterval = %v", cfg.RotationMinInterval)
	}
	if cfg.RotationWaitMax != 2500*time.Millisecond {
		t.Errorf("RotationWaitMax = %v", cfg.RotationWaitMax)
	}
	if cfg.TimeoutRetryMax != 4 {
		t.Errorf("TimeoutRetryMax = %d", cfg.TimeoutRetryMax)
	}
	if cfg.TimeoutBackoffBase != 200*time.Millisecond {
		t.Errorf("TimeoutBackoffBase = %v", cfg.TimeoutBackoffBase)
	}
	if cfg.TimeoutBackoffMax != 1600*time.Millisecond {
		t.Errorf("TimeoutBackoffMax = %v", cfg.TimeoutBackoffMax)
	}
	if cfg.TTLQuotaExceeded != 10*time.Second || cfg.TTLConnectionFailed != 20*time.Second ||
		cfg.TTLTLSFailed != 30*time.Second || cfg.TTLTimeout != 40*time.Second || cfg.TTLManual != 50*time.Second {
		t.Errorf("TTL overrides not applied: %+v", cfg)
	}
	if len(cfg.CORSAllowedOrigins) != 2 ||
		cfg.CORSAllowedOrigins[0] != "http://localhost:5173" ||
		cfg.CORSAllowedOrigins[1] != "https://example.test" {
		t.Errorf("CORSAllowedOrigins = %v", cfg.CORSAllowedOrigins)
	}
	if cfg.BurnPurgeInterval != 15*time.Second {
		t.Errorf("BurnPurgeInterval = %v", cfg.BurnPurgeInterval)
	}
}

func TestLoadInvalidValues(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "port not integer", key: "ROTATOR_PORT", value: "abc"},
		{name: "port zero", key: "ROTATOR_PORT", value: "0"},
		{name: "port too high", key: "ROTATOR_PORT", value: "70000"},
		{name: "log level", key: "LOG_LEVEL", value: "trace"},
		{name: "egress source", key: "EGRESS_SOURCE", value: "ssh"},
		{name: "max attempts zero", key: "ROTATION_MAX_ATTEMPTS", value: "0"},
		{name: "max attempts negative", key: "ROTATION_MAX_ATTEMPTS", value: "-1"},
		{name: "min interval negative", key: "ROTATION_MIN_INTERVAL_MS", value: "-1"},
		{name: "wait max negative", key: "ROTATION_WAIT_MAX_MS", value: "-1"},
		{name: "retry max zero", key: "TIMEOUT_RETRY_MAX", value: "0"},
		{name: "backoff base zero", key: "TIMEOUT_BACKOFF_BASE_MS", value: "0"},
		{name: "backoff max negative", key: "TIMEOUT_BACKOFF_MAX_MS", value: "-1"},
		{name: "backoff max below base", key: "TIMEOUT_BACKOFF_BASE_MS", value: "9000"},
		{name: "ttl quota negative", key: "TTL_QUOTA_EXCEEDED", value: "-1"},
		{name: "ttl connection zero", key: "TTL_CONNECTION_FAILED", value: "0"},
		{name: "ttl tls negative", key: "TTL_TLS_FAILED", value: "-10"},
		{name: "ttl timeout negative", key: "TTL_TIMEOUT", value: "-1"},
		{name: "ttl manual negative", key: "TTL_MANUAL", value: "-5"},
		{name: "cors empty", key: "CORS_ALLOWED_ORIGINS", value: " , "},
		{name: "purge interval zero", key: "BURN_PURGE_INTERVAL_SECONDS", value: "0"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatalf("Load() with %s=%q: expected error", tc.key, tc.value)
			}
		})
	}
}
