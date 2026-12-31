package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSelectVersionEnvOverridesRequestHeader(t *testing.T) {
	upstream, err := NewUpstream(UpstreamOptions{
		BaseURL:       "https://upstream.example/v1",
		ClientVersion: "2.6.7",
	})
	if err != nil {
		t.Fatalf("NewUpstream() error = %v", err)
	}
	headers := http.Header{}
	headers.Set("x-opencode-version", "2.0.0")
	headers.Set("User-Agent", "opencode/latest/2.0.0/cli")

	if got := upstream.selectVersion(headers); got != "2.6.7" {
		t.Fatalf("selectVersion() = %q, want configured env version 2.6.7", got)
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"messages":[]}`))
	req.Header = headers
	plan, err := upstream.Plan(req)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if plan.Version != "2.6.7" {
		t.Fatalf("Plan() version = %q, want 2.6.7", plan.Version)
	}
	if plan.ProfileName != jarProfileBun144 {
		t.Fatalf("Plan() profile = %q, want %q", plan.ProfileName, jarProfileBun144)
	}
	if got := plan.Headers.Get("User-Agent"); got != "opencode/latest/2.6.7/cli" {
		t.Fatalf("User-Agent = %q, want configured version", got)
	}
}
