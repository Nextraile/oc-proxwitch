//go:build manual

package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	fhttp "github.com/bogdanfinn/fhttp"

	"rotator/backend/internal/rotation"
)

func fingerprintField(section map[string]any, key string) string {
	value, ok := section[key]
	if !ok || value == nil {
		return "<absent>"
	}
	return fmt.Sprint(value)
}

func TestFingerprintManual(t *testing.T) {
	upstream, err := NewUpstream(UpstreamOptions{BaseURL: "https://opencode.ai/inference/openai/v1"})
	if err != nil {
		t.Fatalf("NewUpstream() error = %v", err)
	}
	for _, def := range contractProfiles {
		profile, ok := upstream.profiles[def.name]
		if !ok {
			t.Fatalf("profile %q missing", def.name)
		}
		forwarder := NewForwarder(upstream)
		client, err := forwarder.newClient(rotation.Lease{IP: "manual-" + def.name}, profile)
		if err != nil {
			t.Fatalf("profile %s: newClient() error = %v", def.name, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		req, err := fhttp.NewRequestWithContext(ctx, http.MethodGet, "https://tls.peet.ws/api/all", nil)
		if err != nil {
			cancel()
			client.CloseIdleConnections()
			t.Fatalf("profile %s: NewRequest() error = %v", def.name, err)
		}
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			client.CloseIdleConnections()
			fmt.Printf("PROFILE %s ERROR request_failed=%v\n", def.name, err)
			t.Errorf("profile %s: request failed: %v", def.name, err)
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		cancel()
		client.CloseIdleConnections()
		if readErr != nil {
			fmt.Printf("PROFILE %s ERROR read_failed=%v\n", def.name, readErr)
			t.Errorf("profile %s: read failed: %v", def.name, readErr)
			continue
		}

		var result map[string]any
		if err := json.Unmarshal(body, &result); err != nil {
			fmt.Printf("PROFILE %s ERROR decode_failed=%v body=%s\n", def.name, err, string(body))
			t.Errorf("profile %s: decode failed: %v", def.name, err)
			continue
		}
		tlsSection, _ := result["tls"].(map[string]any)
		http2Section, _ := result["http2"].(map[string]any)
		ja3 := fingerprintField(tlsSection, "ja3")
		ja3Match := ja3 == def.ja3
		http2JSON := "<absent>"
		if len(http2Section) > 0 {
			encoded, _ := json.Marshal(http2Section)
			http2JSON = string(encoded)
		}
		fmt.Printf("PROFILE %s\n  ja3=%s\n  ja3_hash=%s\n  ja4=%s\n  peetprint=%s\n  peetprint_hash=%s\n  akamai=%s\n  akamai_hash=%s\n  expected_ja3=%s\n  ja3_match=%v\n  want_http2=%v\n  http2=%s\n",
			def.name,
			ja3,
			fingerprintField(tlsSection, "ja3_hash"),
			fingerprintField(tlsSection, "ja4"),
			fingerprintField(tlsSection, "peetprint"),
			fingerprintField(tlsSection, "peetprint_hash"),
			fingerprintField(http2Section, "akamai_fingerprint"),
			fingerprintField(http2Section, "akamai_fingerprint_hash"),
			def.ja3,
			ja3Match,
			def.http2,
			http2JSON,
		)
		if !ja3Match {
			t.Errorf("profile %s: ja3 = %q, want %q", def.name, ja3, def.ja3)
		}
	}
}
