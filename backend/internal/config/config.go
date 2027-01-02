package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// LogLevel controls logging verbosity.
type LogLevel string

const (
	LogLevelDebug LogLevel = "debug"
	LogLevelInfo  LogLevel = "info"
	LogLevelWarn  LogLevel = "warn"
	LogLevelError LogLevel = "error"
)

// Valid reports whether l is a supported log level.
func (l LogLevel) Valid() bool {
	switch l {
	case LogLevelDebug, LogLevelInfo, LogLevelWarn, LogLevelError:
		return true
	default:
		return false
	}
}

// EgressSource identifies the provider used to obtain candidate IPs.
type EgressSource string

const (
	EgressSourceWarp   EgressSource = "warp"
	EgressSourceManual EgressSource = "manual"
)

// Valid reports whether e is a supported egress source.
func (e EgressSource) Valid() bool {
	return e == EgressSourceWarp || e == EgressSourceManual
}

// EgressMode controls whether outbound traffic requires a lease dialer.
type EgressMode string

const (
	EgressModeProxy EgressMode = "proxy"
	EgressModeTun   EgressMode = "tun"
)

// Valid reports whether m is a supported egress mode.
func (m EgressMode) Valid() bool {
	return m == EgressModeProxy || m == EgressModeTun
}

// WarpRotateMode selects how WARP obtains a new exit IP.
type WarpRotateMode string

const (
	WarpRotateModeControlAPI WarpRotateMode = "control-api"
	WarpRotateModeStatic     WarpRotateMode = "static"
)

// Valid reports whether m is a supported WARP rotation mode.
func (m WarpRotateMode) Valid() bool {
	return m == WarpRotateModeControlAPI || m == WarpRotateModeStatic
}

// Config holds validated runtime configuration.
type Config struct {
	Port     int
	DBPath   string
	LogLevel LogLevel
	LogDir   string

	EgressSource       EgressSource
	EgressMode         EgressMode
	WarpRotateCommand  string
	WarpProxyAddr      string
	WarpRotateMode     WarpRotateMode
	WarpProxyPort      int
	WarpRotateURL      string
	WarpRotateToken    string
	WarpRotateCooldown time.Duration
	WarpVerifyTrace    bool
	ManualProxyFile    string

	RotationMaxAttempts int
	RotationMinInterval time.Duration
	RotationWaitMax     time.Duration
	FailureCooldown     time.Duration

	TimeoutRetryMax    int
	TimeoutBackoffBase time.Duration
	TimeoutBackoffMax  time.Duration

	TTLQuotaExceeded    time.Duration
	TTLConnectionFailed time.Duration
	TTLTLSFailed        time.Duration
	TTLTimeout          time.Duration
	TTLManual           time.Duration

	CORSAllowedOrigins []string
	BurnPurgeInterval  time.Duration

	OpenCodeUpstreamURL   string
	OpenCodeAnthropicURL  string
	OpenCodeModelsURL     string
	OpenCodeAPIKey        string
	OpenCodeClientVersion string
	OpenCodeDefaultModel  string

	ModelDiscoveryEnabled  bool
	ModelDiscoveryInterval time.Duration
	ModelDiscoveryURL      string

	GatewayMaxRetries          int
	GatewayProbeThresholdBytes int64
	GatewayProbeMaxTokens      int
	GatewayProbeEnabled        bool
	GatewayMaxRetryBodyBytes   int64
	GatewayUpstreamTimeout     time.Duration

	AutoRecycleEnabled   bool
	AutoRecycleThreshold int
	AutoRecycleCommand   string
}

const (
	defaultPort                  = "8787"
	defaultDBPath                = "./data/rotator.db"
	defaultLogLevel              = "info"
	defaultLogDir                = "./logs"
	defaultEgressSource          = "warp"
	defaultEgressMode            = "proxy"
	defaultWarpRotateCommand     = "warp-cli disconnect && warp-cli registration delete && warp-cli registration new && warp-cli connect"
	defaultWarpProxyPort         = "40001"
	defaultWarpRotateURL         = "http://warp-rotating-proxy:40001/_rotate"
	defaultWarpRotateCooldown    = "15"
	defaultWarpVerifyTrace       = "false"
	defaultManualProxyFile       = "./data/proxies.txt"
	defaultRotationMaxAttempts   = "5"
	defaultRotationMinIntervalMS = "3000"
	defaultRotationWaitMaxMS     = "15000"
	defaultFailureCooldownSecs   = "300"
	defaultTimeoutRetryMax       = "3"
	defaultTimeoutBackoffBaseMS  = "1000"
	defaultTimeoutBackoffMaxMS   = "8000"
	defaultTTLQuotaExceeded      = "86400"
	defaultTTLConnectionFailed   = "600"
	defaultTTLTLSFailed          = "600"
	defaultTTLTimeout            = "120"
	defaultTTLManual             = "86400"
	defaultCORSAllowedOrigins    = "http://localhost:5173"
	defaultBurnPurgeIntervalSecs = "60"

	defaultOpenCodeAnthropicURL       = "https://opencode.ai/inference/anthropic/v1/messages"
	defaultOpenCodeModelsURL          = "https://opencode.ai/inference/v1/models"
	defaultOpenCodeAPIKey             = "public"
	defaultOpenCodeClientVersion      = "2.6.7"
	defaultOpenCodeDefaultModel       = "big-pickle"
	defaultModelDiscoveryEnabled      = "true"
	defaultModelDiscoveryIntervalSecs = "300"
	defaultGatewayMaxRetries          = "7"
	defaultGatewayProbeThresholdBytes = "102400"
	defaultGatewayProbeMaxTokens      = "1"
	defaultGatewayProbeEnabled        = "true"
	defaultGatewayMaxRetryBodyBytes   = "10485760"
	defaultGatewayUpstreamTimeoutMS   = "120000"
	defaultAutoRecycleEnabled         = "false"
	defaultAutoRecycleThreshold       = "50"
)

// Load reads and validates configuration from environment variables.
func Load() (Config, error) {
	cfg := Config{
		DBPath:            envOr("ROTATOR_DB_PATH", defaultDBPath),
		WarpRotateCommand: envOr("WARP_ROTATE_COMMAND", defaultWarpRotateCommand),
		WarpProxyAddr:     envOr("WARP_PROXY_ADDR", ""),
		WarpRotateMode:    WarpRotateMode(envOr("WARP_ROTATE_MODE", string(WarpRotateModeControlAPI))),
		WarpRotateURL:     envOr("WARP_ROTATE_URL", defaultWarpRotateURL),
		WarpRotateToken:   envOr("WARP_ROTATE_TOKEN", ""),
		ManualProxyFile:   envOr("MANUAL_PROXY_FILE", defaultManualProxyFile),
		LogLevel:          LogLevel(envOr("LOG_LEVEL", defaultLogLevel)),
		LogDir:            envOr("LOG_DIR", defaultLogDir),
		EgressSource:      EgressSource(envOr("EGRESS_SOURCE", defaultEgressSource)),
		EgressMode:        EgressMode(envOr("EGRESS_MODE", defaultEgressMode)),
	}

	port, err := intFromEnv("ROTATOR_PORT", defaultPort)
	if err != nil {
		return Config{}, err
	}
	if port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("ROTATOR_PORT must be between 1 and 65535, got %d", port)
	}
	cfg.Port = port

	if !cfg.LogLevel.Valid() {
		return Config{}, fmt.Errorf("LOG_LEVEL must be one of debug, info, warn, error, got %q", cfg.LogLevel)
	}
	if !cfg.EgressSource.Valid() {
		return Config{}, fmt.Errorf("EGRESS_SOURCE must be warp or manual, got %q", cfg.EgressSource)
	}
	if !cfg.EgressMode.Valid() {
		return Config{}, fmt.Errorf("EGRESS_MODE must be proxy or tun, got %q", cfg.EgressMode)
	}
	cfg.WarpVerifyTrace, err = boolFromEnv("WARP_VERIFY_TRACE", defaultWarpVerifyTrace)
	if err != nil {
		return Config{}, err
	}

	cfg.RotationMaxAttempts, err = positiveIntFromEnv("ROTATION_MAX_ATTEMPTS", defaultRotationMaxAttempts)
	if err != nil {
		return Config{}, err
	}
	minIntervalMS, err := nonNegativeIntFromEnv("ROTATION_MIN_INTERVAL_MS", defaultRotationMinIntervalMS)
	if err != nil {
		return Config{}, err
	}
	cfg.RotationMinInterval = time.Duration(minIntervalMS) * time.Millisecond
	waitMaxMS, err := positiveIntFromEnv("ROTATION_WAIT_MAX_MS", defaultRotationWaitMaxMS)
	if err != nil {
		return Config{}, err
	}
	cfg.RotationWaitMax = time.Duration(waitMaxMS) * time.Millisecond
	cfg.FailureCooldown, err = positiveSecondsFromEnv("ROTATE_ON_FAILURE_COOLDOWN", defaultFailureCooldownSecs)
	if err != nil {
		return Config{}, err
	}

	cfg.TimeoutRetryMax, err = positiveIntFromEnv("TIMEOUT_RETRY_MAX", defaultTimeoutRetryMax)
	if err != nil {
		return Config{}, err
	}
	backoffBaseMS, err := positiveIntFromEnv("TIMEOUT_BACKOFF_BASE_MS", defaultTimeoutBackoffBaseMS)
	if err != nil {
		return Config{}, err
	}
	backoffMaxMS, err := positiveIntFromEnv("TIMEOUT_BACKOFF_MAX_MS", defaultTimeoutBackoffMaxMS)
	if err != nil {
		return Config{}, err
	}
	if backoffMaxMS < backoffBaseMS {
		return Config{}, fmt.Errorf("TIMEOUT_BACKOFF_MAX_MS (%d) must be >= TIMEOUT_BACKOFF_BASE_MS (%d)", backoffMaxMS, backoffBaseMS)
	}
	cfg.TimeoutBackoffBase = time.Duration(backoffBaseMS) * time.Millisecond
	cfg.TimeoutBackoffMax = time.Duration(backoffMaxMS) * time.Millisecond

	cfg.TTLQuotaExceeded, err = positiveSecondsFromEnv("TTL_QUOTA_EXCEEDED", defaultTTLQuotaExceeded)
	if err != nil {
		return Config{}, err
	}
	cfg.TTLConnectionFailed, err = positiveSecondsFromEnv("TTL_CONNECTION_FAILED", defaultTTLConnectionFailed)
	if err != nil {
		return Config{}, err
	}
	cfg.TTLTLSFailed, err = positiveSecondsFromEnv("TTL_TLS_FAILED", defaultTTLTLSFailed)
	if err != nil {
		return Config{}, err
	}
	cfg.TTLTimeout, err = positiveSecondsFromEnv("TTL_TIMEOUT", defaultTTLTimeout)
	if err != nil {
		return Config{}, err
	}
	cfg.TTLManual, err = positiveSecondsFromEnv("TTL_MANUAL", defaultTTLManual)
	if err != nil {
		return Config{}, err
	}

	origins, err := parseOrigins(envOr("CORS_ALLOWED_ORIGINS", defaultCORSAllowedOrigins))
	if err != nil {
		return Config{}, err
	}
	cfg.CORSAllowedOrigins = origins

	purgeSeconds, err := positiveIntFromEnv("BURN_PURGE_INTERVAL_SECONDS", defaultBurnPurgeIntervalSecs)
	if err != nil {
		return Config{}, err
	}
	cfg.BurnPurgeInterval = time.Duration(purgeSeconds) * time.Second

	cfg.OpenCodeUpstreamURL = envOr("OPENCODE_UPSTREAM_URL", "")
	if cfg.OpenCodeUpstreamURL == "" {
		return Config{}, fmt.Errorf("OPENCODE_UPSTREAM_URL is required")
	}
	if err := validateHTTPURL("OPENCODE_UPSTREAM_URL", cfg.OpenCodeUpstreamURL); err != nil {
		return Config{}, err
	}
	cfg.OpenCodeAnthropicURL = envOr("OPENCODE_ANTHROPIC_URL", defaultOpenCodeAnthropicURL)
	if err := validateHTTPURL("OPENCODE_ANTHROPIC_URL", cfg.OpenCodeAnthropicURL); err != nil {
		return Config{}, err
	}
	cfg.OpenCodeModelsURL = envOr("OPENCODE_MODELS_URL", defaultOpenCodeModelsURL)
	if err := validateHTTPURL("OPENCODE_MODELS_URL", cfg.OpenCodeModelsURL); err != nil {
		return Config{}, err
	}
	cfg.OpenCodeAPIKey = envOr("OPENCODE_API_KEY", defaultOpenCodeAPIKey)
	cfg.OpenCodeClientVersion = envOr("OPENCODE_CLIENT_VERSION", defaultOpenCodeClientVersion)
	cfg.OpenCodeDefaultModel = envOr("OPENCODE_DEFAULT_MODEL", defaultOpenCodeDefaultModel)

	cfg.ModelDiscoveryEnabled, err = boolFromEnv("MODEL_DISCOVERY_ENABLED", defaultModelDiscoveryEnabled)
	if err != nil {
		return Config{}, err
	}
	discoveryIntervalSecs, err := positiveIntFromEnv("MODEL_DISCOVERY_INTERVAL_SECONDS", defaultModelDiscoveryIntervalSecs)
	if err != nil {
		return Config{}, err
	}
	cfg.ModelDiscoveryInterval = time.Duration(discoveryIntervalSecs) * time.Second
	cfg.ModelDiscoveryURL = envOr("MODEL_DISCOVERY_URL", cfg.OpenCodeModelsURL)
	if err := validateHTTPURL("MODEL_DISCOVERY_URL", cfg.ModelDiscoveryURL); err != nil {
		return Config{}, err
	}

	cfg.GatewayMaxRetries, err = positiveIntFromEnv("GATEWAY_MAX_RETRIES", defaultGatewayMaxRetries)
	if err != nil {
		return Config{}, err
	}
	cfg.GatewayProbeThresholdBytes, err = positiveInt64FromEnv("GATEWAY_PROBE_THRESHOLD_BYTES", defaultGatewayProbeThresholdBytes)
	if err != nil {
		return Config{}, err
	}
	cfg.GatewayProbeMaxTokens, err = positiveIntFromEnv("GATEWAY_PROBE_MAX_TOKENS", defaultGatewayProbeMaxTokens)
	if err != nil {
		return Config{}, err
	}
	cfg.GatewayProbeEnabled, err = boolFromEnv("GATEWAY_PROBE_ENABLED", defaultGatewayProbeEnabled)
	if err != nil {
		return Config{}, err
	}
	cfg.GatewayMaxRetryBodyBytes, err = positiveInt64FromEnv("GATEWAY_MAX_RETRY_BODY_BYTES", defaultGatewayMaxRetryBodyBytes)
	if err != nil {
		return Config{}, err
	}
	timeoutMS, err := positiveIntFromEnv("GATEWAY_UPSTREAM_TIMEOUT_MS", defaultGatewayUpstreamTimeoutMS)
	if err != nil {
		return Config{}, err
	}
	cfg.GatewayUpstreamTimeout = time.Duration(timeoutMS) * time.Millisecond

	cfg.AutoRecycleEnabled, err = boolFromEnv("AUTO_RECYCLE_ENABLED", defaultAutoRecycleEnabled)
	if err != nil {
		return Config{}, err
	}
	cfg.AutoRecycleThreshold, err = positiveIntFromEnv("AUTO_RECYCLE_THRESHOLD", defaultAutoRecycleThreshold)
	if err != nil {
		return Config{}, err
	}
	cfg.AutoRecycleCommand = envOr("AUTO_RECYCLE_COMMAND", "")

	if !cfg.WarpRotateMode.Valid() {
		return Config{}, fmt.Errorf("WARP_ROTATE_MODE must be control-api or static, got %q", cfg.WarpRotateMode)
	}
	cfg.WarpProxyPort, err = intFromEnv("WARP_PROXY_PORT", defaultWarpProxyPort)
	if err != nil {
		return Config{}, err
	}
	if cfg.WarpProxyPort < 1 || cfg.WarpProxyPort > 65535 {
		return Config{}, fmt.Errorf("WARP_PROXY_PORT must be between 1 and 65535, got %d", cfg.WarpProxyPort)
	}
	if err := validateHTTPURL("WARP_ROTATE_URL", cfg.WarpRotateURL); err != nil {
		return Config{}, err
	}
	cfg.WarpRotateCooldown, err = positiveSecondsFromEnv("WARP_ROTATE_COOLDOWN", defaultWarpRotateCooldown)
	if err != nil {
		return Config{}, err
	}

	if cfg.EgressSource == EgressSourceWarp {
		switch cfg.WarpRotateMode {
		case WarpRotateModeControlAPI:
			if strings.TrimSpace(cfg.WarpProxyAddr) != "" {
				if err := validateControlProxyURL(cfg.WarpProxyAddr); err != nil {
					return Config{}, err
				}
			} else if strings.TrimSpace(cfg.WarpRotateCommand) == "" {
				return Config{}, fmt.Errorf("WARP_ROTATE_COMMAND is required when EGRESS_SOURCE is warp and WARP_PROXY_ADDR is empty")
			}
		case WarpRotateModeStatic:
			if strings.TrimSpace(cfg.WarpProxyAddr) == "" {
				return Config{}, fmt.Errorf("WARP_PROXY_ADDR is required when EGRESS_SOURCE is warp and WARP_ROTATE_MODE is static")
			}
			if err := validateProxyURL("WARP_PROXY_ADDR", cfg.WarpProxyAddr); err != nil {
				return Config{}, err
			}
		}
	} else if strings.TrimSpace(cfg.WarpProxyAddr) != "" {
		if err := validateProxyURL("WARP_PROXY_ADDR", cfg.WarpProxyAddr); err != nil {
			return Config{}, err
		}
	}
	if cfg.EgressSource == EgressSourceManual && strings.TrimSpace(cfg.ManualProxyFile) == "" {
		return Config{}, fmt.Errorf("MANUAL_PROXY_FILE is required when EGRESS_SOURCE is manual")
	}
	if strings.TrimSpace(cfg.DBPath) == "" {
		return Config{}, fmt.Errorf("ROTATOR_DB_PATH must not be empty")
	}

	return cfg, nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func intFromEnv(key, fallback string) (int, error) {
	raw := envOr(key, fallback)
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer, got %q", key, raw)
	}
	return value, nil
}

func positiveIntFromEnv(key, fallback string) (int, error) {
	value, err := intFromEnv(key, fallback)
	if err != nil {
		return 0, err
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s must be positive, got %d", key, value)
	}
	return value, nil
}

func nonNegativeIntFromEnv(key, fallback string) (int, error) {
	value, err := intFromEnv(key, fallback)
	if err != nil {
		return 0, err
	}
	if value < 0 {
		return 0, fmt.Errorf("%s must not be negative, got %d", key, value)
	}
	return value, nil
}

func positiveInt64FromEnv(key, fallback string) (int64, error) {
	raw := envOr(key, fallback)
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer, got %q", key, raw)
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s must be positive, got %d", key, value)
	}
	return value, nil
}

func boolFromEnv(key, fallback string) (bool, error) {
	raw := envOr(key, fallback)
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean, got %q", key, raw)
	}
	return value, nil
}

func validateHTTPURL(key, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("%s must be a valid http(s) URL, got %q", key, raw)
	}
	return nil
}

func validateProxyURL(key, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "socks5") {
		return fmt.Errorf("%s must be a valid http:// or socks5:// proxy URL, got %q", key, raw)
	}
	return nil
}

func validateControlProxyURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err == nil && parsed.Scheme == "socks5" {
		return fmt.Errorf("WARP_PROXY_ADDR=%q uses legacy socks5 in control-api mode; use http://warp-rotating-proxy:40001, leave WARP_PROXY_ADDR empty for CLI/TUN mode, or use EGRESS_SOURCE=manual", raw)
	}
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" || parsed.Scheme != "http" {
		return fmt.Errorf("WARP_PROXY_ADDR=%q must be an http:// proxy URL in control-api mode; use http://warp-rotating-proxy:40001, leave WARP_PROXY_ADDR empty for CLI/TUN mode, or use EGRESS_SOURCE=manual", raw)
	}
	return nil
}

func positiveSecondsFromEnv(key, fallback string) (time.Duration, error) {
	seconds, err := positiveIntFromEnv(key, fallback)
	if err != nil {
		return 0, err
	}
	return time.Duration(seconds) * time.Second, nil
}

func parseOrigins(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		origins = append(origins, origin)
	}
	if len(origins) == 0 {
		return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS must contain at least one origin")
	}
	return origins, nil
}
