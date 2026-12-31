package metrics

import (
	"strings"
	"testing"
	"time"
)

func TestGatewayMetricsNamesAndLabels(t *testing.T) {
	m := New()
	m.RecordGatewayRequest("/v1/chat/completions", "POST", 200, 150*time.Millisecond)
	m.RecordGatewayRequest("/v1/chat/completions", "POST", 429, 50*time.Millisecond)
	m.IncGatewayQuotaExceeded()
	m.IncGatewayRetry(GatewayRetrySuccess)
	m.IncGatewayRetry(GatewayRetryFailed)
	m.IncGatewayProbe(GatewayProbeOK)
	m.IncGatewayProbe(GatewayProbeQuota)
	m.IncGatewayProbe(GatewayProbeConnFail)
	m.IncGatewayProbe(GatewayProbeTimeout)
	m.IncGatewayProbe(GatewayProbeUpstream)
	m.IncGatewayRotationWait(GatewayWaitCompleted)
	m.IncGatewayRotationWait(GatewayWaitTimeout)
	m.IncGatewayUpstreamError("5xx")
	m.IncGatewayRetry("invalid")
	m.IncGatewayProbe("invalid")
	m.IncGatewayRotationWait("invalid")
	m.IncGatewayUpstreamError("")

	out := m.String()
	want := []string{
		`gateway_requests_total{endpoint="/v1/chat/completions",method="POST",status="200"} 1`,
		`gateway_requests_total{endpoint="/v1/chat/completions",method="POST",status="429"} 1`,
		`gateway_request_duration_seconds{endpoint="/v1/chat/completions"} 0.200000`,
		`gateway_quota_exceeded_total 1`,
		`gateway_retries_total{outcome="success"} 1`,
		`gateway_retries_total{outcome="failed"} 1`,
		`gateway_probes_total{outcome="ok"} 1`,
		`gateway_probes_total{outcome="quota_exceeded"} 1`,
		`gateway_probes_total{outcome="connection_failed"} 1`,
		`gateway_probes_total{outcome="timeout"} 1`,
		`gateway_probes_total{outcome="upstream_error"} 1`,
		`gateway_rotation_waits_total{outcome="completed"} 1`,
		`gateway_rotation_waits_total{outcome="timeout"} 1`,
		`gateway_upstream_errors_total{status_class="5xx"} 1`,
	}
	for _, line := range want {
		if !strings.Contains(out, line+"\n") {
			t.Errorf("metrics output missing %q\n%s", line, out)
		}
	}
	for _, metric := range []string{
		"gateway_requests_total", "gateway_request_duration_seconds",
		"gateway_quota_exceeded_total", "gateway_retries_total",
		"gateway_probes_total", "gateway_rotation_waits_total",
		"gateway_upstream_errors_total",
	} {
		if !strings.Contains(out, "# TYPE "+metric+" counter\n") {
			t.Errorf("metrics output missing TYPE line for %s", metric)
		}
	}
}
