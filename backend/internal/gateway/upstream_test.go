package gateway

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	utls "github.com/bogdanfinn/utls"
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

func contractProfileByName(t *testing.T, name string) struct {
	name    string
	ja3     string
	sigAlgs []string
	http2   bool
} {
	t.Helper()
	for _, def := range contractProfiles {
		if def.name == name {
			return def
		}
	}
	t.Fatalf("contract profile %q not found", name)
	return struct {
		name    string
		ja3     string
		sigAlgs []string
		http2   bool
	}{}
}

func keyShareGroupsFromProfile(t *testing.T, name, ja3 string, sigAlgs []string, http2 bool) []utls.CurveID {
	t.Helper()
	profile, err := buildClientProfile(name, ja3, sigAlgs, http2)
	if err != nil {
		t.Fatalf("buildClientProfile(%s) error = %v", name, err)
	}
	spec, err := profile.GetClientHelloSpec()
	if err != nil {
		t.Fatalf("GetClientHelloSpec(%s) error = %v", name, err)
	}
	for _, ext := range spec.Extensions {
		keyShare, ok := ext.(*utls.KeyShareExtension)
		if !ok {
			continue
		}
		groups := make([]utls.CurveID, 0, len(keyShare.KeyShares))
		for _, share := range keyShare.KeyShares {
			groups = append(groups, share.Group)
		}
		return groups
	}
	t.Fatalf("profile %s has no KeyShareExtension", name)
	return nil
}

func TestBuildClientProfileKeySharesMatchJA3(t *testing.T) {
	with4588 := contractProfileByName(t, jarProfileGo124)
	without4588 := contractProfileByName(t, jarProfileBun12)

	cases := []struct {
		name    string
		profile struct {
			name    string
			ja3     string
			sigAlgs []string
			http2   bool
		}
		want []utls.CurveID
	}{
		{
			name:    "ja3_with_group_4588_sends_hybrid_and_x25519",
			profile: with4588,
			want:    []utls.CurveID{utls.X25519MLKEM768, utls.X25519},
		},
		{
			name:    "ja3_without_group_4588_sends_x25519_only",
			profile: without4588,
			want:    []utls.CurveID{utls.X25519},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := keyShareGroupsFromProfile(t, tc.profile.name, tc.profile.ja3, tc.profile.sigAlgs, tc.profile.http2)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("key share groups = %v, want %v", got, tc.want)
			}
		})
	}
}
