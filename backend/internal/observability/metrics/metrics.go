package metrics

import (
	"fmt"
	"io"
	"strings"
	"sync"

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

// Metrics holds the Prometheus counters defined in architecture/sse.md.
type Metrics struct {
	mu sync.Mutex
	counters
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

// String renders all counters in Prometheus text exposition format.
func (m *Metrics) String() string {
	m.mu.Lock()
	c := m.counters
	m.mu.Unlock()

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
	return b.String()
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
