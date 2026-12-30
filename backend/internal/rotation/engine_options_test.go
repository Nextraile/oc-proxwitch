package rotation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"rotator/backend/internal/domain"
)

func TestEngineTriggerWithOptionsNoteAndState(t *testing.T) {
	store := newMemStore()
	started := make(chan struct{})
	release := make(chan struct{})
	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(ctx context.Context) (string, error) {
			close(started)
			select {
			case <-release:
				return "203.0.113.10", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}),
		Pool: poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
	})
	engine := mustEngine(t, store, searcher, EngineOptions{})
	if engine.ActiveIP() != nil {
		t.Fatalf("ActiveIP() before first rotation = %v, want nil (R18)", engine.ActiveIP())
	}
	if engine.CurrentRotationID() != "" {
		t.Fatalf("CurrentRotationID() before rotation = %q, want empty", engine.CurrentRotationID())
	}

	longNote := strings.Repeat("a", 501)
	if _, err := engine.TriggerWithOptions(context.Background(), TriggerOptions{
		Trigger: domain.TriggerManual,
		Note:    longNote,
	}); !errors.Is(err, domain.ErrNoteTooLong) {
		t.Fatalf("TriggerWithOptions(long note) error = %v, want ErrNoteTooLong", err)
	}
	if engine.CurrentRotationID() != "" {
		t.Fatal("long note started a rotation")
	}

	rot, err := engine.TriggerWithOptions(context.Background(), TriggerOptions{
		Trigger: domain.TriggerManual,
		Note:    "debugging suspect IP",
	})
	if err != nil {
		t.Fatalf("TriggerWithOptions() error = %v", err)
	}
	if engine.CurrentRotationID() != rot.ID {
		t.Fatalf("CurrentRotationID() = %q, want %q", engine.CurrentRotationID(), rot.ID)
	}
	waitForClosed(t, started)
	stored, err := store.Get(context.Background(), rot.ID)
	if err != nil {
		t.Fatalf("store.Get() error = %v", err)
	}
	if stored.Note != "debugging suspect IP" {
		t.Fatalf("stored note = %q, want debugging suspect IP", stored.Note)
	}

	close(release)
	if _, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second); err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	activeIP := engine.ActiveIP()
	if activeIP == nil || *activeIP != "203.0.113.10" {
		t.Fatalf("ActiveIP() = %v, want 203.0.113.10", activeIP)
	}
	if engine.CurrentRotationID() != "" {
		t.Fatalf("CurrentRotationID() after completion = %q, want empty", engine.CurrentRotationID())
	}
}
