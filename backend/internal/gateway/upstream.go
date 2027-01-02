package gateway

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
	utls "github.com/bogdanfinn/utls"
)

const (
	defaultAnthropicURL  = "https://opencode.ai/inference/anthropic/v1/messages"
	defaultModelsURL     = "https://opencode.ai/inference/v1/models"
	defaultAPIKey        = "public"
	defaultClientChannel = "latest"
	defaultClientName    = "cli"
	defaultClientVersion = "2.6.7"
	defaultDefaultModel  = "big-pickle"
	defaultAnthropicVer  = "2023-06-01"
	jarProfileGo124      = "go-1.24"
	jarProfileBun12      = "bun-1.2.x"
	jarProfileBun130     = "bun-1.3.0-to-1.3.13"
	jarProfileBun1314    = "bun-1.3.14"
	jarProfileBun142     = "bun-1.4.2"
	jarProfileBun144     = "bun-1.4.4"
	sessionIDPattern     = `^ses_[0-9a-f]{12}[0-9A-Za-z]{14}$`
	traceParentPattern   = `^([0-9a-f]{2})-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$`
	b3Pattern            = `^([0-9a-f]{32})-([0-9a-f]{16})(-[01])?$`
	semverPattern        = `^v?(\d+)\.(\d+)\.(\d+)(?:[-+].*)?$`
	semverSegmentPattern = `\d+\.\d+\.\d+`
)

var (
	sessionIDRegex     = regexp.MustCompile(sessionIDPattern)
	traceParentRegex   = regexp.MustCompile(traceParentPattern)
	b3Regex            = regexp.MustCompile(b3Pattern)
	semverRegex        = regexp.MustCompile(semverPattern)
	semverSegmentRegex = regexp.MustCompile(semverSegmentPattern)
)

// EndpointFamily identifies the upstream protocol family for an exposed path.
type EndpointFamily string

const (
	FamilyUnknown    EndpointFamily = ""
	FamilyOpenAIChat EndpointFamily = "chat"
	FamilyResponses  EndpointFamily = "responses"
	FamilyMessages   EndpointFamily = "messages"
)

// UpstreamOptions configures the upstream contract implementation.
type UpstreamOptions struct {
	BaseURL         string
	AnthropicURL    string
	ModelsURL       string
	APIKey          string
	ClientChannel   string
	ClientName      string
	ClientVersion   string
	VersionFallback string
	DefaultModel    string
}

type profileDefinition struct {
	name    string
	ja3     string
	sigAlgs []string
	http2   bool
	client  profiles.ClientProfile
}

// Upstream holds contract mapping, header synthesis, and TLS profiles.
type Upstream struct {
	baseURL      string
	anthropicURL string
	modelsURL    string
	apiKey       string
	channel      string
	clientName   string
	version      string
	fallback     string
	defaultModel string
	profiles     map[string]profileDefinition
}

// RequestPlan is the per-request upstream mapping and synthesized headers.
type RequestPlan struct {
	Method      string
	Target      string
	Host        string
	Path        string
	Family      EndpointFamily
	Headers     http.Header
	ProfileName string
	Profile     profileDefinition
	Version     string
	Model       string
}

var contractProfiles = []struct {
	name    string
	ja3     string
	sigAlgs []string
	http2   bool
}{
	{
		name: jarProfileGo124,
		ja3:  "771,4865-4866-4867-49195-49199-49196-49200-52393-52392-49161-49171-49162-49172,0-11-65281-23-18-5-10-13-16-43-51,4588-29-23-24-25,0",
		sigAlgs: []string{
			"rsa_pss_rsae_sha256", "ecdsa_secp256r1_sha256", "ed25519",
			"rsa_pss_rsae_sha384", "rsa_pss_rsae_sha512", "rsa_pkcs1_sha256",
			"rsa_pkcs1_sha384", "rsa_pkcs1_sha512", "ecdsa_secp384r1_sha384",
			"ecdsa_secp521r1_sha512", "rsa_pkcs1_sha1", "ecdsa_sha1",
		},
		http2: true,
	},
	{
		name: jarProfileBun12,
		ja3:  "771,4865-4866-4867-49195-49199-49196-49200-52393-52392-49161-49171-49162-49172-156-157-47-53,0-23-65281-10-11-35-16-5-13-18-51-45-43-21,29-23-24,0",
		sigAlgs: []string{
			"ecdsa_secp256r1_sha256", "rsa_pss_rsae_sha256", "rsa_pkcs1_sha256",
			"ecdsa_secp384r1_sha384", "rsa_pss_rsae_sha384", "rsa_pkcs1_sha384",
			"rsa_pss_rsae_sha512", "rsa_pkcs1_sha512", "rsa_pkcs1_sha1",
		},
	},
	{
		name: jarProfileBun130,
		ja3:  "771,4865-4866-4867-49195-49199-49196-49200-52393-52392-49161-49171-49162-49172-156-157-47-53,0-23-65281-10-11-35-16-5-13-18-51-45-43-21,29-23-24,0",
		sigAlgs: []string{
			"ecdsa_secp256r1_sha256", "rsa_pss_rsae_sha256", "rsa_pkcs1_sha256",
			"ecdsa_secp384r1_sha384", "rsa_pss_rsae_sha384", "rsa_pkcs1_sha384",
			"rsa_pss_rsae_sha512", "rsa_pkcs1_sha512", "rsa_pkcs1_sha1",
		},
	},
	{
		name: jarProfileBun1314,
		ja3:  "771,4865-4866-4867-49195-49199-49196-49200-52393-52392-49161-49171-49162-49172-156-157-47-53,0-23-65281-10-11-35-16-5-13-18-51-45-43-21,29-23-24,0",
		sigAlgs: []string{
			"ecdsa_secp256r1_sha256", "rsa_pss_rsae_sha256", "rsa_pkcs1_sha256",
			"ecdsa_secp384r1_sha384", "rsa_pss_rsae_sha384", "rsa_pkcs1_sha384",
			"rsa_pss_rsae_sha512", "rsa_pkcs1_sha512", "rsa_pkcs1_sha1",
		},
	},
	{
		name: jarProfileBun142,
		ja3:  "771,4865-4866-4867-49195-49199-49196-49200-52393-52392-49161-49171-49162-49172-156-157-47-53,0-23-65281-10-11-35-16-5-13-18-51-45-43,4588-29-23-24,0",
		sigAlgs: []string{
			"ecdsa_secp256r1_sha256", "rsa_pss_rsae_sha256", "rsa_pkcs1_sha256",
			"ecdsa_secp384r1_sha384", "rsa_pss_rsae_sha384", "rsa_pkcs1_sha384",
			"rsa_pss_rsae_sha512", "rsa_pkcs1_sha512", "rsa_pkcs1_sha1",
		},
	},
	{
		name: jarProfileBun144,
		ja3:  "771,4865-4866-4867-49195-49199-49196-49200-52393-52392-49161-49171-49162-49172-156-157-47-53,0-23-65281-10-11-35-16-5-13-18-51-45-43,4588-29-23-24,0",
		sigAlgs: []string{
			"ecdsa_secp256r1_sha256", "rsa_pss_rsae_sha256", "rsa_pkcs1_sha256",
			"ecdsa_secp384r1_sha384", "rsa_pss_rsae_sha384", "rsa_pkcs1_sha384",
			"rsa_pss_rsae_sha512", "rsa_pkcs1_sha512", "ed25519",
			"ecdsa_secp521r1_sha512", "rsa_pkcs1_sha1",
		},
	},
}

var contractSignatureNames = map[string]string{
	"ecdsa_secp256r1_sha256": "ECDSAWithP256AndSHA256",
	"rsa_pss_rsae_sha256":    "PSSWithSHA256",
	"rsa_pkcs1_sha256":       "PKCS1WithSHA256",
	"ecdsa_secp384r1_sha384": "ECDSAWithP384AndSHA384",
	"rsa_pss_rsae_sha384":    "PSSWithSHA384",
	"rsa_pkcs1_sha384":       "PKCS1WithSHA384",
	"rsa_pss_rsae_sha512":    "PSSWithSHA512",
	"rsa_pkcs1_sha512":       "PKCS1WithSHA512",
	"ed25519":                "Ed25519",
	"ecdsa_secp521r1_sha512": "ECDSAWithP521AndSHA512",
	"rsa_pkcs1_sha1":         "PKCS1WithSHA1",
	"ecdsa_sha1":             "ECDSAWithSHA1",
}

// NewUpstream validates the upstream contract and builds the TLS profiles.
// BaseURL excludes endpoint paths: the gateway appends /chat/completions and
// /responses (the contract default includes /inference/openai/v1).
func NewUpstream(opts UpstreamOptions) (*Upstream, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("gateway: upstream base URL is required")
	}
	if err := validateURL(baseURL); err != nil {
		return nil, fmt.Errorf("gateway: upstream base URL: %w", err)
	}
	anthropicURL := strings.TrimSpace(opts.AnthropicURL)
	if anthropicURL == "" {
		anthropicURL = defaultAnthropicURL
	}
	if err := validateURL(anthropicURL); err != nil {
		return nil, fmt.Errorf("gateway: anthropic URL: %w", err)
	}
	modelsURL := strings.TrimSpace(opts.ModelsURL)
	if modelsURL == "" {
		modelsURL = defaultModelsURL
	}
	if err := validateURL(modelsURL); err != nil {
		return nil, fmt.Errorf("gateway: models URL: %w", err)
	}
	apiKey := strings.TrimSpace(opts.APIKey)
	if apiKey == "" {
		apiKey = defaultAPIKey
	}
	channel := strings.TrimSpace(opts.ClientChannel)
	if channel == "" {
		channel = defaultClientChannel
	}
	clientName := strings.TrimSpace(opts.ClientName)
	if clientName == "" {
		clientName = defaultClientName
	}
	fallback := strings.TrimSpace(opts.VersionFallback)
	if fallback == "" {
		fallback = defaultClientVersion
	}
	defaultModel := strings.TrimSpace(opts.DefaultModel)
	if defaultModel == "" {
		defaultModel = defaultDefaultModel
	}
	u := &Upstream{
		baseURL:      baseURL,
		anthropicURL: anthropicURL,
		modelsURL:    modelsURL,
		apiKey:       apiKey,
		channel:      channel,
		clientName:   clientName,
		version:      strings.TrimSpace(opts.ClientVersion),
		fallback:     fallback,
		defaultModel: defaultModel,
		profiles:     make(map[string]profileDefinition, len(contractProfiles)),
	}
	for _, def := range contractProfiles {
		client, err := buildClientProfile(def.name, def.ja3, def.sigAlgs, def.http2)
		if err != nil {
			return nil, fmt.Errorf("gateway: build TLS profile %s: %w", def.name, err)
		}
		u.profiles[def.name] = profileDefinition{
			name:    def.name,
			ja3:     def.ja3,
			sigAlgs: def.sigAlgs,
			http2:   def.http2,
			client:  client,
		}
	}
	return u, nil
}

func validateURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("invalid URL %q", raw)
	}
	return nil
}

// keyShareCurvesForJA3 selects TLS 1.3 key shares matching the JA3 curve list.
// Group 4588 is X25519MLKEM768; peers that select it via HelloRetryRequest
// reject clients that do not offer its key share.
func keyShareCurvesForJA3(ja3 string) []string {
	parts := strings.Split(ja3, ",")
	if len(parts) >= 4 {
		for _, curve := range strings.Split(parts[3], "-") {
			if curve == "4588" {
				return []string{"X25519MLKEM768", "X25519"}
			}
		}
	}
	return []string{"X25519"}
}

func buildClientProfile(name, ja3 string, contractAlgs []string, http2 bool) (profiles.ClientProfile, error) {
	sigAlgs := make([]string, 0, len(contractAlgs))
	for _, alg := range contractAlgs {
		mapped, ok := contractSignatureNames[alg]
		if !ok {
			return profiles.ClientProfile{}, fmt.Errorf("unknown signature algorithm %q", alg)
		}
		sigAlgs = append(sigAlgs, mapped)
	}
	alpn := []string{"http/1.1"}
	if http2 {
		alpn = []string{"h2", "http/1.1"}
	}
	factory, err := tls_client.GetSpecFactoryFromJa3String(
		ja3, sigAlgs, nil,
		[]string{"1.3", "1.2"},
		keyShareCurvesForJA3(ja3),
		alpn, nil, nil, nil, nil, 0,
	)
	if err != nil {
		return profiles.ClientProfile{}, err
	}
	if _, err := factory(); err != nil {
		return profiles.ClientProfile{}, err
	}
	base := profiles.Chrome_133
	helloID := utls.ClientHelloID{
		Client:      "rotator-" + name,
		Version:     "1",
		SpecFactory: factory,
	}
	return profiles.NewClientProfile(
		helloID,
		base.GetSettings(),
		base.GetSettingsOrder(),
		base.GetPseudoHeaderOrder(),
		base.GetConnectionFlow(),
		base.GetPriorities(),
		base.GetHeaderPriority(),
	), nil
}

// Target maps an exposed /v1/* path to its configured upstream URL.
func (u *Upstream) Target(path, rawQuery string) (string, EndpointFamily, error) {
	switch path {
	case "/v1/chat/completions":
		return appendQuery(u.baseURL+"/chat/completions", rawQuery), FamilyOpenAIChat, nil
	case "/v1/responses":
		return appendQuery(u.baseURL+"/responses", rawQuery), FamilyResponses, nil
	case "/v1/messages":
		return appendQuery(u.anthropicURL, rawQuery), FamilyMessages, nil
	case "/v1/models":
		return appendQuery(u.modelsURL, rawQuery), FamilyUnknown, nil
	}
	if strings.HasPrefix(path, "/v1/models/") {
		suffix := strings.TrimPrefix(path, "/v1/models")
		return appendQuery(u.modelsURL+suffix, rawQuery), FamilyUnknown, nil
	}
	if strings.HasPrefix(path, "/v1/") {
		rest := strings.TrimPrefix(path, "/v1/")
		return appendQuery(u.baseURL+"/"+rest, rawQuery), FamilyUnknown, nil
	}
	return "", FamilyUnknown, fmt.Errorf("gateway: unsupported path %q", path)
}

func appendQuery(target, rawQuery string) string {
	if rawQuery == "" {
		return target
	}
	if strings.Contains(target, "?") {
		return target + "&" + rawQuery
	}
	return target + "?" + rawQuery
}

// Plan maps an inbound request to its upstream target and synthesized headers.
func (u *Upstream) Plan(r *http.Request) (*RequestPlan, error) {
	target, family, err := u.Target(r.URL.Path, r.URL.RawQuery)
	if err != nil {
		return nil, err
	}
	version := u.selectVersion(r.Header)
	profileName := profileForVersion(version)
	profile, ok := u.profiles[profileName]
	if !ok {
		return nil, fmt.Errorf("gateway: unknown TLS profile %q", profileName)
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return nil, fmt.Errorf("gateway: parse upstream target: %w", err)
	}
	headers, err := u.headers(r, family, version, profile)
	if err != nil {
		return nil, err
	}
	return &RequestPlan{
		Method:      r.Method,
		Target:      target,
		Host:        parsed.Host,
		Path:        r.URL.Path,
		Family:      family,
		Headers:     headers,
		ProfileName: profileName,
		Profile:     profile,
		Version:     version,
	}, nil
}

func (u *Upstream) selectVersion(headers http.Header) string {
	if isValidSemver(u.version) {
		return normalizeVersion(u.version)
	}
	if raw := strings.TrimSpace(headers.Get("x-opencode-version")); isValidSemver(raw) {
		return normalizeVersion(raw)
	}
	if ua := strings.TrimSpace(headers.Get("user-agent")); strings.HasPrefix(strings.ToLower(ua), "opencode") {
		if match := semverSegmentRegex.FindString(ua); match != "" && isValidSemver(match) {
			return normalizeVersion(match)
		}
	}
	if isValidSemver(u.fallback) {
		return normalizeVersion(u.fallback)
	}
	return defaultClientVersion
}

func normalizeVersion(raw string) string {
	return strings.TrimPrefix(strings.TrimSpace(raw), "v")
}

func isValidSemver(raw string) bool {
	return semverRegex.MatchString(strings.TrimSpace(raw))
}

func profileForVersion(version string) string {
	parsed, ok := parseSemver(version)
	if !ok {
		return jarProfileBun144
	}
	cmp := func(major, minor, patch int) int {
		if parsed[0] != major {
			if parsed[0] < major {
				return -1
			}
			return 1
		}
		if parsed[1] != minor {
			if parsed[1] < minor {
				return -1
			}
			return 1
		}
		if parsed[2] != patch {
			if parsed[2] < patch {
				return -1
			}
			return 1
		}
		return 0
	}
	switch {
	case cmp(0, 0, 53) < 0:
		return jarProfileGo124
	case cmp(0, 15, 0) < 0:
		return jarProfileBun12
	case cmp(1, 15, 5) < 0:
		return jarProfileBun130
	case cmp(1, 19, 4) < 0:
		return jarProfileBun1314
	case cmp(2, 0, 0) < 0:
		return jarProfileBun144
	case cmp(2, 1, 3) < 0:
		return jarProfileBun142
	default:
		return jarProfileBun144
	}
}

func parseSemver(raw string) ([3]int, bool) {
	var out [3]int
	match := semverRegex.FindStringSubmatch(strings.TrimSpace(raw))
	if match == nil {
		return out, false
	}
	for i := 0; i < 3; i++ {
		value := 0
		for _, ch := range match[i+1] {
			value = value*10 + int(ch-'0')
		}
		out[i] = value
	}
	return out, true
}

func (u *Upstream) headers(r *http.Request, family EndpointFamily, version string, profile profileDefinition) (http.Header, error) {
	out := make(http.Header)
	out.Set("Authorization", "Bearer "+u.apiKey)
	out.Set("Content-Type", "application/json")
	out.Set("Accept", "*/*")
	out.Set("User-Agent", fmt.Sprintf("opencode/%s/%s/%s", u.channel, version, u.clientName))
	out.Set("x-opencode-client", u.clientName)

	own := strings.TrimSpace(r.Header.Get("x-opencode-session-id"))
	if !sessionIDRegex.MatchString(own) {
		own = ""
	}
	affinity := firstHeaderValue(r.Header, "x-opencode-session", "x-session-affinity", "x-session-id")
	if affinity == "" {
		affinity = own
	}
	if own == "" {
		own = affinity
	}
	if own == "" {
		own = generateSessionID(u.now())
	}
	if affinity == "" {
		affinity = own
	}
	out.Set("x-opencode-session", affinity)
	out.Set("x-opencode-session-id", own)
	out.Set("x-session-affinity", affinity)
	out.Set("x-session-id", affinity)

	parent := firstHeaderValue(r.Header, "x-opencode-parent-session-id", "x-parent-session-id")
	if validParentSession(parent) {
		out.Set("x-opencode-parent-session-id", parent)
		out.Set("x-parent-session-id", parent)
	}
	project := strings.TrimSpace(r.Header.Get("x-opencode-project"))
	if !validProject(project) {
		project = "global"
	}
	out.Set("x-opencode-project", project)

	b3, traceparent := u.traceHeaders(r.Header, own)
	out.Set("b3", b3)
	out.Set("traceparent", traceparent)

	if family == FamilyMessages {
		out.Set("x-api-key", u.apiKey)
		anthropicVersion := strings.TrimSpace(r.Header.Get("anthropic-version"))
		if anthropicVersion == "" || strings.ContainsAny(anthropicVersion, "\r\n") {
			anthropicVersion = defaultAnthropicVer
		}
		out.Set("anthropic-version", anthropicVersion)
		if beta := r.Header.Get("anthropic-beta"); beta != "" && !strings.ContainsAny(beta, "\r\n") {
			out.Set("anthropic-beta", beta)
		}
	}
	if profile.http2 {
		out.Set("Accept-Encoding", "gzip")
	} else {
		out.Set("Accept-Encoding", "gzip, deflate, br, zstd")
		out.Set("Connection", "keep-alive")
	}
	return out, nil
}

func (u *Upstream) now() time.Time {
	return time.Now()
}

func firstHeaderValue(headers http.Header, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(headers.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

func validProject(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && !strings.ContainsAny(value, "\r\n\x00")
}

func validParentSession(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && !strings.ContainsAny(value, "\r\n\x00")
}

func (u *Upstream) traceHeaders(headers http.Header, sessionID string) (string, string) {
	b3 := strings.TrimSpace(headers.Get("b3"))
	traceparent := strings.TrimSpace(headers.Get("traceparent"))
	b3Match := b3Regex.FindStringSubmatch(b3)
	tpMatch := traceParentRegex.FindStringSubmatch(traceparent)
	if b3Match != nil && tpMatch != nil && b3Match[1] == tpMatch[2] && b3Match[2] == tpMatch[3] &&
		!isZeroHex(b3Match[1]) && !isZeroHex(b3Match[2]) {
		return b3, traceparent
	}
	sum := sha256.Sum256([]byte(sessionID))
	traceID := hex.EncodeToString(sum[:16])
	spanID := hex.EncodeToString(sum[16:24])
	if isZeroHex(traceID) {
		traceID = strings.Repeat("0", 31) + "1"
	}
	if isZeroHex(spanID) {
		spanID = strings.Repeat("0", 15) + "1"
	}
	return traceID + "-" + spanID + "-1", "00-" + traceID + "-" + spanID + "-01"
}

func isZeroHex(value string) bool {
	for _, ch := range value {
		if ch != '0' {
			return false
		}
	}
	return true
}

func generateSessionID(now time.Time) string {
	timePart := fmt.Sprintf("%012x", uint64(now.UnixMilli())&0xffffffffffff)
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	random := make([]byte, 14)
	if _, err := rand.Read(random); err != nil {
		sum := sha256.Sum256([]byte(now.String()))
		copy(random, sum[:14])
	}
	var b strings.Builder
	b.WriteString("ses_")
	b.WriteString(timePart)
	for _, value := range random {
		b.WriteByte(alphabet[int(value)%len(alphabet)])
	}
	return b.String()
}

// buildProbeBody constructs the minimal family-specific probe payload (R20).
func (u *Upstream) buildProbeBody(family EndpointFamily, model string, maxTokens int) ([]byte, bool, error) {
	if model == "" {
		model = u.defaultModel
	}
	var payload map[string]any
	switch family {
	case FamilyMessages:
		payload = map[string]any{
			"model":      model,
			"max_tokens": maxTokens,
			"stream":     false,
			"messages": []map[string]string{
				{"role": "user", "content": "ping"},
			},
		}
	case FamilyResponses:
		payload = map[string]any{
			"model":      model,
			"input":      "ping",
			"max_tokens": maxTokens,
			"stream":     false,
		}
	case FamilyOpenAIChat:
		payload = map[string]any{
			"model":      model,
			"max_tokens": maxTokens,
			"stream":     false,
			"messages": []map[string]string{
				{"role": "user", "content": "ping"},
			},
		}
	default:
		return nil, false, nil
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, false, err
	}
	return body, true, nil
}
