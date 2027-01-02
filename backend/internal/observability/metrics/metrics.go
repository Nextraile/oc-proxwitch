package metrics

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"rotator/backend/internal/domain"
)

// CandidateOutcome is the result of a candidate evaluation.
type CandidateOutcome string

const (
	CandidateValid     CandidateOutcome = "valid"
	CandidateBurned    CandidateOutcome = "burned"
	CandidateUnchanged CandidateOutcome = "unchanged"
)

// PurgeSource identifies why a burned IP was purged.
type PurgeSource string

const (
	PurgeSourceTTL    PurgeSource = "ttl"
	PurgeSourceManual PurgeSource = "manual"
)

var (
	rotationTriggers = []domain.Trigger{
		domain.TriggerReactive,
		domain.TriggerManual,
	}
	candidateOutcomes = []CandidateOutcome{
		CandidateValid,
		CandidateBurned,
		CandidateUnchanged,
	}
	burnReasons = []domain.BurnReason{
		domain.BurnReasonQuotaExceeded,
		domain.BurnReasonConnectionFailed,
		domain.BurnReasonTLSFailed,
		domain.BurnReasonTimeout,
		domain.BurnReasonManual,
	}
	purgeSources = []PurgeSource{
		PurgeSourceTTL,
		PurgeSourceManual,
	}
)

type counters struct {
	rotations  [2]uint64
	candidates [3]uint64
	burns      [5]uint64
	retries    uint64
	purged     [2]uint64
}

// Gateway metric outcome labels.
const (
	GatewayRetrySuccess  = "success"
	GatewayRetryFailed   = "failed"
	GatewayProbeOK       = "ok"
	GatewayProbeQuota    = "quota_exceeded"
	GatewayProbeConnFail = "connection_failed"
	GatewayProbeTimeout  = "timeout"
	GatewayProbeUpstream = "upstream_error"
	GatewayWaitCompleted = "completed"
	GatewayWaitTimeout   = "timeout"

	GatewayTokenPrompt     = "prompt"
	GatewayTokenCompletion = "completion"
	GatewayTokenTotal      = "total"
)

var (
	gatewayRetryOutcomes = []string{GatewayRetrySuccess, GatewayRetryFailed}
	gatewayProbeOutcomes = []string{
		GatewayProbeOK, GatewayProbeQuota, GatewayProbeConnFail,
		GatewayProbeTimeout, GatewayProbeUpstream,
	}
	gatewayWaitOutcomes    = []string{GatewayWaitCompleted, GatewayWaitTimeout}
	gatewayTokenDirections = []string{
		GatewayTokenPrompt, GatewayTokenCompletion, GatewayTokenTotal,
	}
	gatewayTokenBuckets = []float64{100, 500, 1000, 5000, 10000, 50000, 100000, 500000}
)

type tokenHistogram struct {
	buckets  []uint64
	infCount uint64
	sum      uint64
	count    uint64
}

type gatewayRequestKey struct {
	endpoint string
	method   string
	status   string
}

// Metrics holds the Prometheus counters defined in architecture/sse.md.
type Metrics struct {
	mu sync.Mutex
	counters

	gatewayRequests       map[gatewayRequestKey]uint64
	gatewayDuration       map[string]float64
	gatewayQuotaExceeded  uint64
	gatewayRetries        map[string]uint64
	gatewayProbes         map[string]uint64
	gatewayRotationWaits  map[string]uint64
	gatewayUpstreamErrors map[string]uint64
	gatewayTokens         map[string]uint64
	gatewayTokenHist      map[string]*tokenHistogram
}

// New creates a Metrics collector set.
func New() *Metrics {
	return &Metrics{}
}

// IncRotations records a started rotation by trigger.
func (m *Metrics) IncRotations(trigger domain.Trigger) {
	idx, ok := rotationIndex(trigger)
	if !ok {
		return
	}
	m.mu.Lock()
	m.rotations[idx]++
	m.mu.Unlock()
}

// IncCandidates records a candidate evaluation by outcome.
func (m *Metrics) IncCandidates(outcome CandidateOutcome) {
	idx, ok := candidateIndex(outcome)
	if !ok {
		return
	}
	m.mu.Lock()
	m.candidates[idx]++
	m.mu.Unlock()
}

// IncBurns records an IP added to the burn list by reason.
func (m *Metrics) IncBurns(reason domain.BurnReason) {
	idx, ok := burnIndex(reason)
	if !ok {
		return
	}
	m.mu.Lock()
	m.burns[idx]++
	m.mu.Unlock()
}

// IncRetries records a timeout retry attempt.
func (m *Metrics) IncRetries() {
	m.mu.Lock()
	m.retries++
	m.mu.Unlock()
}

// AddBurnedPurged records burned-list entries removed by source.
func (m *Metrics) AddBurnedPurged(source PurgeSource, count int) {
	if count <= 0 {
		return
	}
	idx, ok := purgeIndex(source)
	if !ok {
		return
	}
	m.mu.Lock()
	m.purged[idx] += uint64(count)
	m.mu.Unlock()
}

// RecordGatewayRequest records one gateway request outcome and duration.
func (m *Metrics) RecordGatewayRequest(endpoint, method string, status int, duration time.Duration) {
	if endpoint == "" {
		endpoint = "unknown"
	}
	key := gatewayRequestKey{
		endpoint: endpoint,
		method:   method,
		status:   strconv.Itoa(status),
	}
	m.mu.Lock()
	if m.gatewayRequests == nil {
		m.gatewayRequests = make(map[gatewayRequestKey]uint64)
	}
	if m.gatewayDuration == nil {
		m.gatewayDuration = make(map[string]float64)
	}
	m.gatewayRequests[key]++
	m.gatewayDuration[endpoint] += duration.Seconds()
	m.mu.Unlock()
}

// IncGatewayQuotaExceeded records an upstream 429 quota response.
func (m *Metrics) IncGatewayQuotaExceeded() {
	m.mu.Lock()
	m.gatewayQuotaExceeded++
	m.mu.Unlock()
}

// IncGatewayRetry records a client request's retry outcome.
func (m *Metrics) IncGatewayRetry(outcome string) {
	if outcome != GatewayRetrySuccess && outcome != GatewayRetryFailed {
		return
	}
	m.mu.Lock()
	if m.gatewayRetries == nil {
		m.gatewayRetries = make(map[string]uint64)
	}
	m.gatewayRetries[outcome]++
	m.mu.Unlock()
}

// IncGatewayProbe records one probe result.
func (m *Metrics) IncGatewayProbe(outcome string) {
	if !containsString(gatewayProbeOutcomes, outcome) {
		return
	}
	m.mu.Lock()
	if m.gatewayProbes == nil {
		m.gatewayProbes = make(map[string]uint64)
	}
	m.gatewayProbes[outcome]++
	m.mu.Unlock()
}

// IncGatewayRotationWait records one WaitForLease outcome.
func (m *Metrics) IncGatewayRotationWait(outcome string) {
	if outcome != GatewayWaitCompleted && outcome != GatewayWaitTimeout {
		return
	}
	m.mu.Lock()
	if m.gatewayRotationWaits == nil {
		m.gatewayRotationWaits = make(map[string]uint64)
	}
	m.gatewayRotationWaits[outcome]++
	m.mu.Unlock()
}

// IncGatewayUpstreamError records an upstream error response by status class.
func (m *Metrics) IncGatewayUpstreamError(statusClass string) {
	if statusClass == "" {
		return
	}
	m.mu.Lock()
	if m.gatewayUpstreamErrors == nil {
		m.gatewayUpstreamErrors = make(map[string]uint64)
	}
	m.gatewayUpstreamErrors[statusClass]++
	m.mu.Unlock()
}

// RecordGatewayTokens records observed token usage and a per-model histogram observation.
func (m *Metrics) RecordGatewayTokens(model string, prompt, completion, total int) {
	if prompt < 0 {
		prompt = 0
	}
	if completion < 0 {
		completion = 0
	}
	if total < 0 {
		total = 0
	}
	if model == "" {
		model = "unknown"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gatewayTokens == nil {
		m.gatewayTokens = make(map[string]uint64)
	}
	m.gatewayTokens[GatewayTokenPrompt] += uint64(prompt)
	m.gatewayTokens[GatewayTokenCompletion] += uint64(completion)
	m.gatewayTokens[GatewayTokenTotal] += uint64(total)
	if m.gatewayTokenHist == nil {
		m.gatewayTokenHist = make(map[string]*tokenHistogram)
	}
	hist := m.gatewayTokenHist[model]
	if hist == nil {
		hist = &tokenHistogram{buckets: make([]uint64, len(gatewayTokenBuckets))}
		m.gatewayTokenHist[model] = hist
	}
	value := float64(total)
	for i, bound := range gatewayTokenBuckets {
		if value <= bound {
			hist.buckets[i]++
		}
	}
	hist.infCount++
	hist.sum += uint64(total)
	hist.count++
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// String renders all counters in Prometheus text exposition format.
func (m *Metrics) String() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.counters

	var b strings.Builder
	b.WriteString("# HELP rotator_rotations_total Rotation jobs started, by trigger.\n")
	b.WriteString("# TYPE rotator_rotations_total counter\n")
	for i, trigger := range rotationTriggers {
		fmt.Fprintf(&b, "rotator_rotations_total{trigger=%q} %d\n", string(trigger), c.rotations[i])
	}

	b.WriteString("# HELP rotator_candidates_total Candidate evaluations, by outcome.\n")
	b.WriteString("# TYPE rotator_candidates_total counter\n")
	for i, outcome := range candidateOutcomes {
		fmt.Fprintf(&b, "rotator_candidates_total{outcome=%q} %d\n", string(outcome), c.candidates[i])
	}

	b.WriteString("# HELP rotator_burns_total IPs added to the burn list, by reason.\n")
	b.WriteString("# TYPE rotator_burns_total counter\n")
	for i, reason := range burnReasons {
		fmt.Fprintf(&b, "rotator_burns_total{reason=%q} %d\n", string(reason), c.burns[i])
	}

	b.WriteString("# HELP rotator_retries_total Timeout retry attempts on the same IP.\n")
	b.WriteString("# TYPE rotator_retries_total counter\n")
	fmt.Fprintf(&b, "rotator_retries_total %d\n", c.retries)

	b.WriteString("# HELP rotator_burned_purged_total Burn-list entries removed, by source.\n")
	b.WriteString("# TYPE rotator_burned_purged_total counter\n")
	for i, source := range purgeSources {
		fmt.Fprintf(&b, "rotator_burned_purged_total{source=%q} %d\n", string(source), c.purged[i])
	}
	m.writeGatewayMetrics(&b)
	return b.String()
}

func (m *Metrics) writeGatewayMetrics(b *strings.Builder) {
	if len(m.gatewayRequests) > 0 {
		keys := make([]gatewayRequestKey, 0, len(m.gatewayRequests))
		for key := range m.gatewayRequests {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].endpoint != keys[j].endpoint {
				return keys[i].endpoint < keys[j].endpoint
			}
			if keys[i].method != keys[j].method {
				return keys[i].method < keys[j].method
			}
			return keys[i].status < keys[j].status
		})
		b.WriteString("# HELP gateway_requests_total Gateway requests handled, by endpoint, method, and status.\n")
		b.WriteString("# TYPE gateway_requests_total counter\n")
		for _, key := range keys {
			fmt.Fprintf(b, "gateway_requests_total{endpoint=%q,method=%q,status=%q} %d\n",
				key.endpoint, key.method, key.status, m.gatewayRequests[key])
		}
	}
	if len(m.gatewayDuration) > 0 {
		endpoints := make([]string, 0, len(m.gatewayDuration))
		for endpoint := range m.gatewayDuration {
			endpoints = append(endpoints, endpoint)
		}
		sort.Strings(endpoints)
		b.WriteString("# HELP gateway_request_duration_seconds Total gateway request time in seconds, by endpoint.\n")
		b.WriteString("# TYPE gateway_request_duration_seconds counter\n")
		for _, endpoint := range endpoints {
			fmt.Fprintf(b, "gateway_request_duration_seconds{endpoint=%q} %s\n",
				endpoint, strconv.FormatFloat(m.gatewayDuration[endpoint], 'f', 6, 64))
		}
	}
	if m.gatewayQuotaExceeded > 0 {
		b.WriteString("# HELP gateway_quota_exceeded_total Upstream 429 quota responses encountered by the gateway.\n")
		b.WriteString("# TYPE gateway_quota_exceeded_total counter\n")
		fmt.Fprintf(b, "gateway_quota_exceeded_total %d\n", m.gatewayQuotaExceeded)
	}
	if len(m.gatewayRetries) > 0 {
		b.WriteString("# HELP gateway_retries_total Client requests that succeeded or failed after retries.\n")
		b.WriteString("# TYPE gateway_retries_total counter\n")
		for _, outcome := range gatewayRetryOutcomes {
			fmt.Fprintf(b, "gateway_retries_total{outcome=%q} %d\n", outcome, m.gatewayRetries[outcome])
		}
	}
	if len(m.gatewayProbes) > 0 {
		b.WriteString("# HELP gateway_probes_total Probe requests sent before large bodies, by outcome.\n")
		b.WriteString("# TYPE gateway_probes_total counter\n")
		for _, outcome := range gatewayProbeOutcomes {
			fmt.Fprintf(b, "gateway_probes_total{outcome=%q} %d\n", outcome, m.gatewayProbes[outcome])
		}
	}
	if len(m.gatewayRotationWaits) > 0 {
		b.WriteString("# HELP gateway_rotation_waits_total Gateway lease waits, by outcome.\n")
		b.WriteString("# TYPE gateway_rotation_waits_total counter\n")
		for _, outcome := range gatewayWaitOutcomes {
			fmt.Fprintf(b, "gateway_rotation_waits_total{outcome=%q} %d\n", outcome, m.gatewayRotationWaits[outcome])
		}
	}
	if len(m.gatewayUpstreamErrors) > 0 {
		classes := make([]string, 0, len(m.gatewayUpstreamErrors))
		for class := range m.gatewayUpstreamErrors {
			classes = append(classes, class)
		}
		sort.Strings(classes)
		b.WriteString("# HELP gateway_upstream_errors_total Upstream error responses seen by the gateway, by status class.\n")
		b.WriteString("# TYPE gateway_upstream_errors_total counter\n")
		for _, class := range classes {
			fmt.Fprintf(b, "gateway_upstream_errors_total{status_class=%q} %d\n", class, m.gatewayUpstreamErrors[class])
		}
	}
	if len(m.gatewayTokens) > 0 {
		b.WriteString("# HELP gateway_tokens_total Token usage observed by the gateway, by direction.\n")
		b.WriteString("# TYPE gateway_tokens_total counter\n")
		for _, direction := range gatewayTokenDirections {
			fmt.Fprintf(b, "gateway_tokens_total{direction=%q} %d\n", direction, m.gatewayTokens[direction])
		}
	}
	if len(m.gatewayTokenHist) > 0 {
		models := make([]string, 0, len(m.gatewayTokenHist))
		for model := range m.gatewayTokenHist {
			models = append(models, model)
		}
		sort.Strings(models)
		b.WriteString("# HELP gateway_requests_tokens_histogram Request total tokens observed by the gateway, by model.\n")
		b.WriteString("# TYPE gateway_requests_tokens_histogram histogram\n")
		for _, model := range models {
			hist := m.gatewayTokenHist[model]
			for i, bound := range gatewayTokenBuckets {
				le := strconv.FormatFloat(bound, 'f', -1, 64)
				fmt.Fprintf(b, "gateway_requests_tokens_histogram_bucket{model=%q,le=%q} %d\n", model, le, hist.buckets[i])
			}
			fmt.Fprintf(b, "gateway_requests_tokens_histogram_bucket{model=%q,le=\"+Inf\"} %d\n", model, hist.infCount)
			fmt.Fprintf(b, "gateway_requests_tokens_histogram_sum{model=%q} %d\n", model, hist.sum)
			fmt.Fprintf(b, "gateway_requests_tokens_histogram_count{model=%q} %d\n", model, hist.count)
		}
	}
}

// WriteTo writes Prometheus text exposition output.
func (m *Metrics) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, m.String())
	return int64(n), err
}

func rotationIndex(trigger domain.Trigger) (int, bool) {
	switch trigger {
	case domain.TriggerReactive:
		return 0, true
	case domain.TriggerManual:
		return 1, true
	default:
		return 0, false
	}
}

func candidateIndex(outcome CandidateOutcome) (int, bool) {
	switch outcome {
	case CandidateValid:
		return 0, true
	case CandidateBurned:
		return 1, true
	case CandidateUnchanged:
		return 2, true
	default:
		return 0, false
	}
}

func burnIndex(reason domain.BurnReason) (int, bool) {
	switch reason {
	case domain.BurnReasonQuotaExceeded:
		return 0, true
	case domain.BurnReasonConnectionFailed:
		return 1, true
	case domain.BurnReasonTLSFailed:
		return 2, true
	case domain.BurnReasonTimeout:
		return 3, true
	case domain.BurnReasonManual:
		return 4, true
	default:
		return 0, false
	}
}

func purgeIndex(source PurgeSource) (int, bool) {
	switch source {
	case PurgeSourceTTL:
		return 0, true
	case PurgeSourceManual:
		return 1, true
	default:
		return 0, false
	}
}
