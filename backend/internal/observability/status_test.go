package observability

import (
	"encoding/json"
	"testing"
	"time"
)

func TestStatusBuilderNoActiveIP_R18(t *testing.T) {
	started := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	now := started.Add(2 * time.Second)
	builder := NewStatusBuilder(StatusBuilderOptions{
		EgressSource: "warp",
		StartedAt:    started,
		Now:          func() time.Time { return now },
	})

	status := builder.Build()
	if status.ActiveIP != nil {
		t.Fatalf("ActiveIP = %v, want nil", status.ActiveIP)
	}
	if status.EgressSource != "warp" {
		t.Fatalf("EgressSource = %q, want warp", status.EgressSource)
	}
	if status.UptimeSeconds != 2 {
		t.Fatalf("UptimeSeconds = %d, want 2", status.UptimeSeconds)
	}
	if status.Searching {
		t.Fatal("Searching = true, want false")
	}
	if status.CurrentRotationID != nil {
		t.Fatalf("CurrentRotationID = %v, want nil", status.CurrentRotationID)
	}

	raw, err := json.Marshal(status)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if len(decoded) != 5 {
		t.Fatalf("JSON fields = %v, want 5 status attributes", decoded)
	}
	active, exists := decoded["active-ip"]
	if !exists || active != nil {
		t.Fatalf("JSON active-ip = %v (exists=%v), want null", active, exists)
	}
	if decoded["egress-source"] != "warp" {
		t.Fatalf("JSON egress-source = %v, want warp", decoded["egress-source"])
	}
	if decoded["uptime-seconds"] != float64(2) {
		t.Fatalf("JSON uptime-seconds = %v, want 2", decoded["uptime-seconds"])
	}
	if decoded["searching"] != false {
		t.Fatalf("JSON searching = %v, want false", decoded["searching"])
	}
	currentRotation, exists := decoded["current-rotation-id"]
	if !exists || currentRotation != nil {
		t.Fatalf("JSON current-rotation-id = %v (exists=%v), want null", currentRotation, exists)
	}
}

func TestStatusBuilderActiveAndSearching(t *testing.T) {
	started := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	now := started.Add(3600 * time.Second)
	activeIP := "203.0.113.42"
	rotationID := "8f3c5e2a-9d4b-4c1e-9c7a-2b1d3e4f5a6b"
	builder := NewStatusBuilder(StatusBuilderOptions{
		EgressSource: "manual",
		StartedAt:    started,
		Now:          func() time.Time { return now },
		State: func() StatusState {
			return StatusState{
				ActiveIP:          &activeIP,
				Searching:         true,
				CurrentRotationID: &rotationID,
			}
		},
	})

	status := builder.Build()
	if status.ActiveIP == nil || *status.ActiveIP != activeIP {
		t.Fatalf("ActiveIP = %v, want %q", status.ActiveIP, activeIP)
	}
	if status.EgressSource != "manual" {
		t.Fatalf("EgressSource = %q, want manual", status.EgressSource)
	}
	if status.UptimeSeconds != 3600 {
		t.Fatalf("UptimeSeconds = %d, want 3600", status.UptimeSeconds)
	}
	if !status.Searching {
		t.Fatal("Searching = false, want true")
	}
	if status.CurrentRotationID == nil || *status.CurrentRotationID != rotationID {
		t.Fatalf("CurrentRotationID = %v, want %q", status.CurrentRotationID, rotationID)
	}
}

func TestStatusBuilderDefaults(t *testing.T) {
	now := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	empty := ""
	builder := NewStatusBuilder(StatusBuilderOptions{
		Now: func() time.Time { return now },
		State: func() StatusState {
			return StatusState{
				ActiveIP:          &empty,
				CurrentRotationID: &empty,
			}
		},
	})

	status := builder.Build()
	if status.ActiveIP != nil {
		t.Fatalf("ActiveIP = %v, want nil", status.ActiveIP)
	}
	if status.CurrentRotationID != nil {
		t.Fatalf("CurrentRotationID = %v, want nil", status.CurrentRotationID)
	}
	if status.EgressSource != "unknown" {
		t.Fatalf("EgressSource = %q, want unknown", status.EgressSource)
	}
	if status.UptimeSeconds != 0 {
		t.Fatalf("UptimeSeconds = %d, want 0", status.UptimeSeconds)
	}
}
