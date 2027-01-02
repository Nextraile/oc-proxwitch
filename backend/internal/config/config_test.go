package config

import (
	"strings"
	"testing"
	"time"
)

var configEnvKeys = []string{
	"ROTATOR_PORT",
	"ROTATOR_DB_PATH",
	"LOG_LEVEL",
	"LOG_DIR",
	"EGRESS_SOURCE",
	"EGRESS_MODE",
	"WARP_ROTATE_COMMAND",
	"WARP_PROXY_ADDR",
	"WARP_ROTATE_MODE",
	"WARP_PROXY_PORT",
	"WARP_ROTATE_URL",
	"WARP_ROTATE_TOKEN",
	"WARP_ROTATE_COOLDOWN",
	"WARP_VERIFY_TRACE",
	"MANUAL_PROXY_FILE",
	"ROTATION_MAX_ATTEMPTS",
	"ROTATION_MIN_INTERVAL_MS",
	"ROTATION_WAIT_MAX_MS",
	"ROTATE_ON_FAILURE_COOLDOWN",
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
	"OPENCODE_UPSTREAM_URL",
	"OPENCODE_ANTHROPIC_URL",
	"OPENCODE_MODELS_URL",
	"OPENCODE_API_KEY",
	"OPENCODE_CLIENT_VERSION",
	"OPENCODE_DEFAULT_MODEL",
	"MODEL_DISCOVERY_ENABLED",
	"MODEL_DISCOVERY_INTERVAL_SECONDS",
	"MODEL_DISCOVERY_URL",
	"GATEWAY_MAX_RETRIES",
	"GATEWAY_PROBE_THRESHOLD_BYTES",
	"GATEWAY_PROBE_MAX_TOKENS",
	"GATEWAY_PROBE_ENABLED",
	"GATEWAY_MAX_RETRY_BODY_BYTES",
	"GATEWAY_UPSTREAM_TIMEOUT_MS",
	"AUTO_RECYCLE_ENABLED",
	"AUTO_RECYCLE_THRESHOLD",
	"AUTO_RECYCLE_COMMAND",
}

func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, key := range configEnvKeys {
		t.Setenv(key, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENCODE_UPSTREAM_URL", "https://upstream.example/v1")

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
	if cfg.LogDir != "./logs" {
		t.Errorf("LogDir = %q, want ./logs", cfg.LogDir)
	}
	if cfg.EgressSource != EgressSourceWarp {
		t.Errorf("EgressSource = %q, want %q", cfg.EgressSource, EgressSourceWarp)
	}
	if cfg.EgressMode != EgressModeProxy {
		t.Errorf("EgressMode = %q, want %q", cfg.EgressMode, EgressModeProxy)
	}
	if cfg.WarpRotateCommand != "warp-cli disconnect && warp-cli registration delete && warp-cli registration new && warp-cli connect" {
		t.Errorf("WarpRotateCommand = %q", cfg.WarpRotateCommand)
	}
	if cfg.WarpProxyAddr != "" {
		t.Errorf("WarpProxyAddr = %q, want empty", cfg.WarpProxyAddr)
	}
	if cfg.WarpRotateMode != WarpRotateModeControlAPI {
		t.Errorf("WarpRotateMode = %q, want %q", cfg.WarpRotateMode, WarpRotateModeControlAPI)
	}
	if cfg.WarpProxyPort != 40001 {
		t.Errorf("WarpProxyPort = %d, want 40001", cfg.WarpProxyPort)
	}
	if cfg.WarpRotateURL != "http://warp-rotating-proxy:40001/_rotate" {
		t.Errorf("WarpRotateURL = %q, want http://warp-rotating-proxy:40001/_rotate", cfg.WarpRotateURL)
	}
	if cfg.WarpRotateToken != "" {
		t.Errorf("WarpRotateToken = %q, want empty", cfg.WarpRotateToken)
	}
	if cfg.WarpRotateCooldown != 15*time.Second {
		t.Errorf("WarpRotateCooldown = %v, want 15s", cfg.WarpRotateCooldown)
	}
	if cfg.WarpVerifyTrace {
		t.Error("WarpVerifyTrace = true, want false")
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
	if cfg.FailureCooldown != 300*time.Second {
		t.Errorf("FailureCooldown = %v, want 300s", cfg.FailureCooldown)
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
	if cfg.OpenCodeUpstreamURL != "https://upstream.example/v1" {
		t.Errorf("OpenCodeUpstreamURL = %q", cfg.OpenCodeUpstreamURL)
	}
	if cfg.OpenCodeAnthropicURL != "https://opencode.ai/inference/anthropic/v1/messages" {
		t.Errorf("OpenCodeAnthropicURL = %q", cfg.OpenCodeAnthropicURL)
	}
	if cfg.OpenCodeModelsURL != "https://opencode.ai/inference/v1/models" {
		t.Errorf("OpenCodeModelsURL = %q", cfg.OpenCodeModelsURL)
	}
	if cfg.OpenCodeAPIKey != "public" {
		t.Errorf("OpenCodeAPIKey = %q, want public", cfg.OpenCodeAPIKey)
	}
	if cfg.OpenCodeClientVersion != "2.6.7" {
		t.Errorf("OpenCodeClientVersion = %q, want 2.6.7", cfg.OpenCodeClientVersion)
	}
	if cfg.OpenCodeDefaultModel != "big-pickle" {
		t.Errorf("OpenCodeDefaultModel = %q, want big-pickle", cfg.OpenCodeDefaultModel)
	}
	if !cfg.ModelDiscoveryEnabled {
		t.Error("ModelDiscoveryEnabled = false, want true")
	}
	if cfg.ModelDiscoveryInterval != 300*time.Second {
		t.Errorf("ModelDiscoveryInterval = %v, want 300s", cfg.ModelDiscoveryInterval)
	}
	if cfg.ModelDiscoveryURL != "https://opencode.ai/inference/v1/models" {
		t.Errorf("ModelDiscoveryURL = %q, want OPENCODE_MODELS_URL default", cfg.ModelDiscoveryURL)
	}
	if cfg.GatewayMaxRetries != 7 {
		t.Errorf("GatewayMaxRetries = %d, want 7", cfg.GatewayMaxRetries)
	}
	if cfg.GatewayProbeThresholdBytes != 102400 {
		t.Errorf("GatewayProbeThresholdBytes = %d, want 102400", cfg.GatewayProbeThresholdBytes)
	}
	if cfg.GatewayProbeMaxTokens != 1 {
		t.Errorf("GatewayProbeMaxTokens = %d, want 1", cfg.GatewayProbeMaxTokens)
	}
	if !cfg.GatewayProbeEnabled {
		t.Error("GatewayProbeEnabled = false, want true")
	}
	if cfg.GatewayMaxRetryBodyBytes != 10485760 {
		t.Errorf("GatewayMaxRetryBodyBytes = %d, want 10485760", cfg.GatewayMaxRetryBodyBytes)
	}
	if cfg.GatewayUpstreamTimeout != 120*time.Second {
		t.Errorf("GatewayUpstreamTimeout = %v, want 120s", cfg.GatewayUpstreamTimeout)
	}
	if cfg.AutoRecycleEnabled {
		t.Error("AutoRecycleEnabled = true, want false")
	}
	if cfg.AutoRecycleThreshold != 50 {
		t.Errorf("AutoRecycleThreshold = %d, want 50", cfg.AutoRecycleThreshold)
	}
	if cfg.AutoRecycleCommand != "" {
		t.Errorf("AutoRecycleCommand = %q, want empty", cfg.AutoRecycleCommand)
	}
}

func TestLoadOverrides(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("ROTATOR_PORT", "9999")
	t.Setenv("ROTATOR_DB_PATH", "/tmp/rotator-test.db")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("LOG_DIR", "./custom-logs")
	t.Setenv("EGRESS_SOURCE", "manual")
	t.Setenv("EGRESS_MODE", "tun")
	t.Setenv("WARP_ROTATE_COMMAND", "custom-rotate")
	t.Setenv("WARP_PROXY_ADDR", "http://warp-rotating-proxy:40001")
	t.Setenv("WARP_ROTATE_MODE", "static")
	t.Setenv("WARP_PROXY_PORT", "40002")
	t.Setenv("WARP_ROTATE_URL", "http://127.0.0.1:40002/_rotate")
	t.Setenv("WARP_ROTATE_TOKEN", "secret-token")
	t.Setenv("WARP_ROTATE_COOLDOWN", "20")
	t.Setenv("WARP_VERIFY_TRACE", "true")
	t.Setenv("MODEL_DISCOVERY_ENABLED", "false")
	t.Setenv("MODEL_DISCOVERY_INTERVAL_SECONDS", "45")
	t.Setenv("MODEL_DISCOVERY_URL", "http://127.0.0.1:9999/discovery/models")
	t.Setenv("MANUAL_PROXY_FILE", "/tmp/proxies.txt")
	t.Setenv("ROTATION_MAX_ATTEMPTS", "7")
	t.Setenv("ROTATION_MIN_INTERVAL_MS", "250")
	t.Setenv("ROTATION_WAIT_MAX_MS", "2500")
	t.Setenv("ROTATE_ON_FAILURE_COOLDOWN", "45")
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
	t.Setenv("OPENCODE_UPSTREAM_URL", "http://127.0.0.1:9999/v1")
	t.Setenv("OPENCODE_ANTHROPIC_URL", "http://127.0.0.1:9999/anthropic/v1/messages")
	t.Setenv("OPENCODE_MODELS_URL", "http://127.0.0.1:9999/models")
	t.Setenv("OPENCODE_API_KEY", "test-key")
	t.Setenv("OPENCODE_CLIENT_VERSION", "1.2.3")
	t.Setenv("OPENCODE_DEFAULT_MODEL", "test-model")
	t.Setenv("GATEWAY_MAX_RETRIES", "3")
	t.Setenv("GATEWAY_PROBE_THRESHOLD_BYTES", "2048")
	t.Setenv("GATEWAY_PROBE_MAX_TOKENS", "2")
	t.Setenv("GATEWAY_PROBE_ENABLED", "false")
	t.Setenv("GATEWAY_MAX_RETRY_BODY_BYTES", "4096")
	t.Setenv("GATEWAY_UPSTREAM_TIMEOUT_MS", "2500")
	t.Setenv("AUTO_RECYCLE_ENABLED", "true")
	t.Setenv("AUTO_RECYCLE_THRESHOLD", "3")
	t.Setenv("AUTO_RECYCLE_COMMAND", "sh /tmp/recycle.sh")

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
	if cfg.LogDir != "./custom-logs" {
		t.Errorf("LogDir = %q", cfg.LogDir)
	}
	if cfg.EgressSource != EgressSourceManual {
		t.Errorf("EgressSource = %q", cfg.EgressSource)
	}
	if cfg.EgressMode != EgressModeTun {
		t.Errorf("EgressMode = %q, want %q", cfg.EgressMode, EgressModeTun)
	}
	if cfg.WarpRotateCommand != "custom-rotate" {
		t.Errorf("WarpRotateCommand = %q", cfg.WarpRotateCommand)
	}
	if cfg.WarpProxyAddr != "http://warp-rotating-proxy:40001" {
		t.Errorf("WarpProxyAddr = %q", cfg.WarpProxyAddr)
	}
	if cfg.WarpRotateMode != WarpRotateModeStatic {
		t.Errorf("WarpRotateMode = %q, want %q", cfg.WarpRotateMode, WarpRotateModeStatic)
	}
	if cfg.WarpProxyPort != 40002 {
		t.Errorf("WarpProxyPort = %d, want 40002", cfg.WarpProxyPort)
	}
	if cfg.WarpRotateURL != "http://127.0.0.1:40002/_rotate" {
		t.Errorf("WarpRotateURL = %q", cfg.WarpRotateURL)
	}
	if cfg.WarpRotateToken != "secret-token" {
		t.Errorf("WarpRotateToken = %q", cfg.WarpRotateToken)
	}
	if cfg.WarpRotateCooldown != 20*time.Second {
		t.Errorf("WarpRotateCooldown = %v, want 20s", cfg.WarpRotateCooldown)
	}
	if !cfg.WarpVerifyTrace {
		t.Error("WarpVerifyTrace = false, want true")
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
	if cfg.FailureCooldown != 45*time.Second {
		t.Errorf("FailureCooldown = %v, want 45s", cfg.FailureCooldown)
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
	if cfg.OpenCodeUpstreamURL != "http://127.0.0.1:9999/v1" {
		t.Errorf("OpenCodeUpstreamURL = %q", cfg.OpenCodeUpstreamURL)
	}
	if cfg.OpenCodeAnthropicURL != "http://127.0.0.1:9999/anthropic/v1/messages" {
		t.Errorf("OpenCodeAnthropicURL = %q", cfg.OpenCodeAnthropicURL)
	}
	if cfg.OpenCodeModelsURL != "http://127.0.0.1:9999/models" {
		t.Errorf("OpenCodeModelsURL = %q", cfg.OpenCodeModelsURL)
	}
	if cfg.OpenCodeAPIKey != "test-key" {
		t.Errorf("OpenCodeAPIKey = %q", cfg.OpenCodeAPIKey)
	}
	if cfg.OpenCodeClientVersion != "1.2.3" {
		t.Errorf("OpenCodeClientVersion = %q, want 1.2.3", cfg.OpenCodeClientVersion)
	}
	if cfg.OpenCodeDefaultModel != "test-model" {
		t.Errorf("OpenCodeDefaultModel = %q, want test-model", cfg.OpenCodeDefaultModel)
	}
	if cfg.ModelDiscoveryEnabled {
		t.Error("ModelDiscoveryEnabled = true, want false")
	}
	if cfg.ModelDiscoveryInterval != 45*time.Second {
		t.Errorf("ModelDiscoveryInterval = %v, want 45s", cfg.ModelDiscoveryInterval)
	}
	if cfg.ModelDiscoveryURL != "http://127.0.0.1:9999/discovery/models" {
		t.Errorf("ModelDiscoveryURL = %q", cfg.ModelDiscoveryURL)
	}
	if cfg.GatewayMaxRetries != 3 {
		t.Errorf("GatewayMaxRetries = %d, want 3", cfg.GatewayMaxRetries)
	}
	if cfg.GatewayProbeThresholdBytes != 2048 {
		t.Errorf("GatewayProbeThresholdBytes = %d, want 2048", cfg.GatewayProbeThresholdBytes)
	}
	if cfg.GatewayProbeMaxTokens != 2 {
		t.Errorf("GatewayProbeMaxTokens = %d, want 2", cfg.GatewayProbeMaxTokens)
	}
	if cfg.GatewayProbeEnabled {
		t.Error("GatewayProbeEnabled = true, want false")
	}
	if cfg.GatewayMaxRetryBodyBytes != 4096 {
		t.Errorf("GatewayMaxRetryBodyBytes = %d, want 4096", cfg.GatewayMaxRetryBodyBytes)
	}
	if cfg.GatewayUpstreamTimeout != 2500*time.Millisecond {
		t.Errorf("GatewayUpstreamTimeout = %v, want 2.5s", cfg.GatewayUpstreamTimeout)
	}
	if !cfg.AutoRecycleEnabled {
		t.Error("AutoRecycleEnabled = false, want true")
	}
	if cfg.AutoRecycleThreshold != 3 {
		t.Errorf("AutoRecycleThreshold = %d, want 3", cfg.AutoRecycleThreshold)
	}
	if cfg.AutoRecycleCommand != "sh /tmp/recycle.sh" {
		t.Errorf("AutoRecycleCommand = %q", cfg.AutoRecycleCommand)
	}
}

func TestRecycleDisabledByDefault_A8(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENCODE_UPSTREAM_URL", "https://upstream.example/v1")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AutoRecycleEnabled {
		t.Fatal("AutoRecycleEnabled = true, want false")
	}
	if cfg.AutoRecycleThreshold != 50 {
		t.Fatalf("AutoRecycleThreshold = %d, want 50", cfg.AutoRecycleThreshold)
	}
	if cfg.AutoRecycleCommand != "" {
		t.Fatalf("AutoRecycleCommand = %q, want empty", cfg.AutoRecycleCommand)
	}
}

func TestLoadWarpModeValidation(t *testing.T) {
	base := func(t *testing.T) {
		t.Helper()
		clearConfigEnv(t)
		t.Setenv("OPENCODE_UPSTREAM_URL", "https://upstream.example/v1")
		t.Setenv("EGRESS_SOURCE", "warp")
	}

	t.Run("control_api_empty_proxy_allows_cli", func(t *testing.T) {
		base(t)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v, want CLI/TUN fallback allowed", err)
		}
		if cfg.WarpProxyAddr != "" {
			t.Fatalf("WarpProxyAddr = %q, want empty", cfg.WarpProxyAddr)
		}
		if cfg.WarpRotateMode != WarpRotateModeControlAPI {
			t.Fatalf("WarpRotateMode = %q, want control-api", cfg.WarpRotateMode)
		}
		if cfg.WarpRotateCommand == "" {
			t.Fatal("WarpRotateCommand = empty, want CLI/TUN command")
		}
	})

	t.Run("control_api_accepts_http_proxy", func(t *testing.T) {
		base(t)
		t.Setenv("WARP_PROXY_ADDR", "http://warp-rotating-proxy:40001")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.WarpProxyAddr != "http://warp-rotating-proxy:40001" {
			t.Fatalf("WarpProxyAddr = %q, want http://warp-rotating-proxy:40001", cfg.WarpProxyAddr)
		}
	})

	t.Run("control_api_rejects_legacy_socks5", func(t *testing.T) {
		base(t)
		t.Setenv("WARP_PROXY_ADDR", "socks5://warp:1080")
		_, err := Load()
		if err == nil {
			t.Fatal("Load() error = nil, want legacy socks5 migration error")
		}
		for _, want := range []string{"http://warp-rotating-proxy:40001", "WARP_PROXY_ADDR", "CLI/TUN", "EGRESS_SOURCE=manual"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("Load() error = %q, want guidance containing %q", err.Error(), want)
			}
		}
	})

	t.Run("static_requires_proxy", func(t *testing.T) {
		base(t)
		t.Setenv("WARP_ROTATE_MODE", "static")
		t.Setenv("WARP_PROXY_ADDR", "")
		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want static proxy requirement error")
		}
	})

	t.Run("static_accepts_existing_proxy_validation", func(t *testing.T) {
		base(t)
		t.Setenv("WARP_ROTATE_MODE", "static")
		t.Setenv("WARP_PROXY_ADDR", "socks5://warp:1080")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.WarpRotateMode != WarpRotateModeStatic {
			t.Fatalf("WarpRotateMode = %q, want static", cfg.WarpRotateMode)
		}
		if cfg.WarpProxyAddr != "socks5://warp:1080" {
			t.Fatalf("WarpProxyAddr = %q, want socks5://warp:1080", cfg.WarpProxyAddr)
		}
	})

	t.Run("static_rejects_invalid_proxy", func(t *testing.T) {
		base(t)
		t.Setenv("WARP_ROTATE_MODE", "static")
		t.Setenv("WARP_PROXY_ADDR", "ftp://warp:1080")
		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want invalid proxy error")
		}
	})
}

func TestLoadLogDirDefaultAndOverride(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENCODE_UPSTREAM_URL", "https://upstream.example/v1")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LogDir != "./logs" {
		t.Fatalf("LogDir default = %q, want ./logs", cfg.LogDir)
	}

	clearConfigEnv(t)
	t.Setenv("OPENCODE_UPSTREAM_URL", "https://upstream.example/v1")
	t.Setenv("LOG_DIR", "./var/logs")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() override error = %v", err)
	}
	if cfg.LogDir != "./var/logs" {
		t.Fatalf("LogDir override = %q, want ./var/logs", cfg.LogDir)
	}
}

func TestLoadClientVersionDefaultAndOverride(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENCODE_UPSTREAM_URL", "https://upstream.example/v1")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.OpenCodeClientVersion != "2.6.7" {
		t.Fatalf("OpenCodeClientVersion default = %q, want 2.6.7", cfg.OpenCodeClientVersion)
	}

	clearConfigEnv(t)
	t.Setenv("OPENCODE_UPSTREAM_URL", "https://upstream.example/v1")
	t.Setenv("OPENCODE_CLIENT_VERSION", "1.2.3")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() override error = %v", err)
	}
	if cfg.OpenCodeClientVersion != "1.2.3" {
		t.Fatalf("OpenCodeClientVersion override = %q, want 1.2.3", cfg.OpenCodeClientVersion)
	}
}

func TestLoadDefaultModelDefaultAndOverride(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENCODE_UPSTREAM_URL", "https://upstream.example/v1")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.OpenCodeDefaultModel != "big-pickle" {
		t.Fatalf("OpenCodeDefaultModel default = %q, want big-pickle", cfg.OpenCodeDefaultModel)
	}

	clearConfigEnv(t)
	t.Setenv("OPENCODE_UPSTREAM_URL", "https://upstream.example/v1")
	t.Setenv("OPENCODE_DEFAULT_MODEL", "custom-model")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() override error = %v", err)
	}
	if cfg.OpenCodeDefaultModel != "custom-model" {
		t.Fatalf("OpenCodeDefaultModel override = %q, want custom-model", cfg.OpenCodeDefaultModel)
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
		{name: "egress mode", key: "EGRESS_MODE", value: "direct"},
		{name: "warp rotate mode", key: "WARP_ROTATE_MODE", value: "legacy"},
		{name: "warp proxy port not integer", key: "WARP_PROXY_PORT", value: "abc"},
		{name: "warp proxy port zero", key: "WARP_PROXY_PORT", value: "0"},
		{name: "warp proxy port too high", key: "WARP_PROXY_PORT", value: "70000"},
		{name: "warp rotate url invalid", key: "WARP_ROTATE_URL", value: "ftp://bad"},
		{name: "warp rotate cooldown zero", key: "WARP_ROTATE_COOLDOWN", value: "0"},
		{name: "warp rotate cooldown negative", key: "WARP_ROTATE_COOLDOWN", value: "-5"},
		{name: "warp rotate cooldown not integer", key: "WARP_ROTATE_COOLDOWN", value: "abc"},
		{name: "warp verify trace invalid", key: "WARP_VERIFY_TRACE", value: "maybe"},
		{name: "max attempts zero", key: "ROTATION_MAX_ATTEMPTS", value: "0"},
		{name: "max attempts negative", key: "ROTATION_MAX_ATTEMPTS", value: "-1"},
		{name: "min interval negative", key: "ROTATION_MIN_INTERVAL_MS", value: "-1"},
		{name: "wait max negative", key: "ROTATION_WAIT_MAX_MS", value: "-1"},
		{name: "failure cooldown zero", key: "ROTATE_ON_FAILURE_COOLDOWN", value: "0"},
		{name: "failure cooldown negative", key: "ROTATE_ON_FAILURE_COOLDOWN", value: "-1"},
		{name: "failure cooldown not integer", key: "ROTATE_ON_FAILURE_COOLDOWN", value: "abc"},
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
		{name: "upstream url missing", key: "OPENCODE_UPSTREAM_URL", value: " "},
		{name: "upstream url invalid", key: "OPENCODE_UPSTREAM_URL", value: "ftp://bad"},
		{name: "models url invalid", key: "OPENCODE_MODELS_URL", value: "ftp://bad"},
		{name: "model discovery enabled invalid", key: "MODEL_DISCOVERY_ENABLED", value: "maybe"},
		{name: "model discovery interval zero", key: "MODEL_DISCOVERY_INTERVAL_SECONDS", value: "0"},
		{name: "model discovery interval negative", key: "MODEL_DISCOVERY_INTERVAL_SECONDS", value: "-1"},
		{name: "model discovery interval not integer", key: "MODEL_DISCOVERY_INTERVAL_SECONDS", value: "abc"},
		{name: "model discovery url invalid", key: "MODEL_DISCOVERY_URL", value: "ftp://bad"},
		{name: "gateway max retries zero", key: "GATEWAY_MAX_RETRIES", value: "0"},
		{name: "probe threshold zero", key: "GATEWAY_PROBE_THRESHOLD_BYTES", value: "0"},
		{name: "probe max tokens zero", key: "GATEWAY_PROBE_MAX_TOKENS", value: "0"},
		{name: "probe enabled invalid", key: "GATEWAY_PROBE_ENABLED", value: "maybe"},
		{name: "max retry body zero", key: "GATEWAY_MAX_RETRY_BODY_BYTES", value: "0"},
		{name: "upstream timeout zero", key: "GATEWAY_UPSTREAM_TIMEOUT_MS", value: "0"},
		{name: "auto recycle enabled invalid", key: "AUTO_RECYCLE_ENABLED", value: "maybe"},
		{name: "auto recycle threshold zero", key: "AUTO_RECYCLE_THRESHOLD", value: "0"},
		{name: "auto recycle threshold negative", key: "AUTO_RECYCLE_THRESHOLD", value: "-1"},
		{name: "auto recycle threshold not integer", key: "AUTO_RECYCLE_THRESHOLD", value: "abc"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearConfigEnv(t)
			if tc.key != "OPENCODE_UPSTREAM_URL" {
				t.Setenv("OPENCODE_UPSTREAM_URL", "https://upstream.example/v1")
			}
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatalf("Load() with %s=%q: expected error", tc.key, tc.value)
			}
		})
	}
}
