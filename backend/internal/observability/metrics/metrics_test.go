package metrics

import (
	"strings"
	"testing"

	"rotator/backend/internal/domain"
)

func TestPrometheusMetricNamesAndLabels(t *testing.T) {
	m := New()
	m.IncRotations(domain.TriggerReactive)
	m.IncRotations(domain.TriggerReactive)
	m.IncRotations(domain.TriggerManual)
	m.IncCandidates(CandidateValid)
	m.IncCandidates(CandidateBurned)
	m.IncCandidates(CandidateBurned)
	m.IncCandidates(CandidateUnchanged)
	m.IncBurns(domain.BurnReasonQuotaExceeded)
	m.IncBurns(domain.BurnReasonConnectionFailed)
	m.IncBurns(domain.BurnReasonTLSFailed)
	m.IncBurns(domain.BurnReasonTimeout)
	m.IncBurns(domain.BurnReasonManual)
	m.IncRetries()
	m.IncRetries()
	m.AddBurnedPurged(PurgeSourceTTL, 3)
	m.AddBurnedPurged(PurgeSourceManual, 1)

	want := map[string]string{
		`rotator_rotations_total{trigger="reactive"}`:     "2",
		`rotator_rotations_total{trigger="manual"}`:       "1",
		`rotator_candidates_total{outcome="valid"}`:       "1",
		`rotator_candidates_total{outcome="burned"}`:      "2",
		`rotator_candidates_total{outcome="unchanged"}`:   "1",
		`rotator_burns_total{reason="quota_exceeded"}`:    "1",
		`rotator_burns_total{reason="connection_failed"}`: "1",
		`rotator_burns_total{reason="tls_failed"}`:        "1",
		`rotator_burns_total{reason="timeout"}`:           "1",
		`rotator_burns_total{reason="manual"}`:            "1",
		`rotator_retries_total`:                           "2",
		`rotator_burned_purged_total{source="ttl"}`:       "3",
		`rotator_burned_purged_total{source="manual"}`:    "1",
	}
	wantTypes := map[string]string{
		"rotator_rotations_total":     "counter",
		"rotator_candidates_total":    "counter",
		"rotator_burns_total":         "counter",
		"rotator_retries_total":       "counter",
		"rotator_burned_purged_total": "counter",
	}

	got := make(map[string]string)
	gotTypes := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSuffix(m.String(), "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "# HELP "):
			continue
		case strings.HasPrefix(line, "# TYPE "):
			fields := strings.Fields(line)
			if len(fields) != 4 {
				t.Fatalf("malformed TYPE line %q", line)
			}
			gotTypes[fields[2]] = fields[3]
		default:
			idx := strings.LastIndex(line, " ")
			if idx < 0 {
				t.Fatalf("malformed metric line %q", line)
			}
			got[line[:idx]] = line[idx+1:]
		}
	}

	if len(got) != len(want) {
		t.Fatalf("metric series = %v, want %v", got, want)
	}
	for series, wantValue := range want {
		if got[series] != wantValue {
			t.Errorf("%s = %q, want %q", series, got[series], wantValue)
		}
	}
	if len(gotTypes) != len(wantTypes) {
		t.Fatalf("metric types = %v, want %v", gotTypes, wantTypes)
	}
	for name, wantType := range wantTypes {
		if gotTypes[name] != wantType {
			t.Errorf("%s type = %q, want %q", name, gotTypes[name], wantType)
		}
	}
}

func TestMetricsIgnoresInvalidLabels(t *testing.T) {
	m := New()
	m.IncRotations(domain.Trigger("periodic"))
	m.IncCandidates(CandidateOutcome("invalid"))
	m.IncBurns(domain.BurnReason("invalid"))
	m.AddBurnedPurged(PurgeSource("invalid"), 2)
	m.AddBurnedPurged(PurgeSourceManual, 0)

	out := m.String()
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "rotator_") && !strings.HasSuffix(line, " 0") {
			t.Fatalf("unexpected non-zero metric line %q", line)
		}
	}
}

func TestMetricsWriteTo(t *testing.T) {
	m := New()
	m.IncRetries()
	var buf strings.Builder
	n, err := m.WriteTo(&buf)
	if err != nil {
		t.Fatalf("WriteTo() error = %v", err)
	}
	if n != int64(buf.Len()) {
		t.Fatalf("WriteTo() n = %d, want %d", n, buf.Len())
	}
	if !strings.Contains(buf.String(), "rotator_retries_total 1\n") {
		t.Fatalf("WriteTo() output missing retry counter:\n%s", buf.String())
	}
}
