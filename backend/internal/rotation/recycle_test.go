package rotation

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"rotator/backend/internal/domain"
)

func TestRecycleThreshold_A8(t *testing.T) {
	flagPath := filepath.Join(t.TempDir(), "data", ".recycle_requested")
	var shutdowns atomic.Int32
	shutdown := make(chan struct{})
	recycler, err := NewRecycler(RecyclerOptions{
		Threshold:    3,
		FlagPath:     flagPath,
		Idle:         func() bool { return true },
		PollInterval: 5 * time.Millisecond,
		Shutdown: func() {
			shutdowns.Add(1)
			close(shutdown)
		},
	})
	if err != nil {
		t.Fatalf("NewRecycler() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- recycler.Run(ctx) }()

	recycler.RecordSuccess()
	recycler.RecordSuccess()
	if _, err := os.Stat(flagPath); !os.IsNotExist(err) {
		t.Fatalf("flag exists before threshold: err=%v", err)
	}
	select {
	case <-shutdown:
		t.Fatal("shutdown called before threshold")
	default:
	}

	recycler.RecordSuccess()
	waitForClosed(t, shutdown)
	if err := <-done; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if _, err := os.Stat(flagPath); err != nil {
		t.Fatalf("recycle flag not written: %v", err)
	}
	if got := shutdowns.Load(); got != 1 {
		t.Fatalf("shutdown calls = %d, want 1", got)
	}
	// A post-threshold success must not trigger a second recycle.
	recycler.RecordSuccess()
	if got := shutdowns.Load(); got != 1 {
		t.Fatalf("shutdown calls after extra success = %d, want 1", got)
	}
}

func TestRecycleBlockedByActiveStreams_A8(t *testing.T) {
	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(context.Context) (string, error) { return "203.0.113.1", nil }),
		Pool:   poolFunc(func(candidate, activeIP domain.IP) bool { return candidate != activeIP }),
	})
	engine := mustEngine(t, newMemStore(), searcher, EngineOptions{})
	engine.StreamStarted()

	flagPath := filepath.Join(t.TempDir(), ".recycle_requested")
	idleSeen := make(chan struct{}, 1)
	shutdown := make(chan struct{})
	recycler, err := NewRecycler(RecyclerOptions{
		Threshold: 1,
		FlagPath:  flagPath,
		Idle: func() bool {
			select {
			case idleSeen <- struct{}{}:
			default:
			}
			return engine.ActiveStreams() == 0 && engine.CurrentRotationID() == ""
		},
		PollInterval: 5 * time.Millisecond,
		Shutdown:     func() { close(shutdown) },
	})
	if err != nil {
		t.Fatalf("NewRecycler() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- recycler.Run(ctx) }()
	recycler.RecordSuccess()
	waitForClosed(t, idleSeen)

	if _, err := os.Stat(flagPath); !os.IsNotExist(err) {
		t.Fatalf("flag written while stream active: err=%v", err)
	}
	select {
	case <-shutdown:
		t.Fatal("shutdown called while stream active")
	default:
	}

	engine.StreamFinished()
	waitForClosed(t, shutdown)
	if err := <-done; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if _, err := os.Stat(flagPath); err != nil {
		t.Fatalf("recycle flag not written after idle: %v", err)
	}
}

func TestRecycleBlockedByInFlightAndRotationIdle_A8(t *testing.T) {
	flagPath := filepath.Join(t.TempDir(), ".recycle_requested")
	idle := atomic.Bool{}
	idle.Store(false)
	var idleChecks atomic.Int32
	shutdown := make(chan struct{})
	recycler, err := NewRecycler(RecyclerOptions{
		Threshold: 1,
		FlagPath:  flagPath,
		Idle: func() bool {
			idleChecks.Add(1)
			return idle.Load()
		},
		PollInterval: 5 * time.Millisecond,
		Shutdown:     func() { close(shutdown) },
	})
	if err != nil {
		t.Fatalf("NewRecycler() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- recycler.Run(ctx) }()
	recycler.RecordSuccess()

	deadline := time.Now().Add(time.Second)
	for idleChecks.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("recycler never checked idle")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := os.Stat(flagPath); !os.IsNotExist(err) {
		t.Fatalf("flag written while idle false: err=%v", err)
	}
	select {
	case <-shutdown:
		t.Fatal("shutdown called while idle false")
	default:
	}

	idle.Store(true)
	waitForClosed(t, shutdown)
	if err := <-done; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if _, err := os.Stat(flagPath); err != nil {
		t.Fatalf("recycle flag not written after idle: %v", err)
	}
}

func TestRecycleCommandFlagAndShutdownOrder_A8(t *testing.T) {
	dir := t.TempDir()
	flagPath := filepath.Join(dir, "state", ".recycle_requested")
	marker := filepath.Join(dir, "command-ran")
	order := make(chan bool, 1)
	recycler, err := NewRecycler(RecyclerOptions{
		Threshold: 1,
		FlagPath:  flagPath,
		Command:   fmt.Sprintf("touch %q", marker),
		Idle:      func() bool { return true },
		Shutdown: func() {
			_, flagErr := os.Stat(flagPath)
			_, markerErr := os.Stat(marker)
			order <- flagErr == nil && markerErr == nil
		},
	})
	if err != nil {
		t.Fatalf("NewRecycler() error = %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- recycler.Run(context.Background()) }()
	recycler.RecordSuccess()

	select {
	case ok := <-order:
		if !ok {
			t.Fatal("flag and command must complete before shutdown callback")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for recycle shutdown")
	}
	if err := <-done; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("recycle command marker missing: %v", err)
	}
}

func TestRecycleFlagWriteFailureDoesNotShutdown_A8(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-directory")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker error = %v", err)
	}
	flagPath := filepath.Join(blocker, ".recycle_requested")
	marker := filepath.Join(dir, "command-ran")
	shutdown := make(chan struct{}, 1)
	var shutdowns atomic.Int32
	recycler, err := NewRecycler(RecyclerOptions{
		Threshold: 1,
		FlagPath:  flagPath,
		Command:   fmt.Sprintf("touch %q", marker),
		Idle:      func() bool { return true },
		Shutdown: func() {
			shutdowns.Add(1)
			shutdown <- struct{}{}
		},
	})
	if err != nil {
		t.Fatalf("NewRecycler() error = %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- recycler.Run(context.Background()) }()
	recycler.RecordSuccess()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Run() error = nil, want flag write error")
		}
	case <-time.After(time.Second):
		t.Fatal("Run() did not return on flag write failure")
	}
	if got := shutdowns.Load(); got != 0 {
		t.Fatalf("shutdown calls after flag write failure = %d, want 0", got)
	}
	select {
	case <-shutdown:
		t.Fatal("shutdown callback called after flag write failure")
	default:
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("recycle command ran on flag write failure: err=%v", err)
	}

	if err := os.Remove(blocker); err != nil {
		t.Fatalf("remove blocker error = %v", err)
	}
	if err := os.MkdirAll(blocker, 0o755); err != nil {
		t.Fatalf("create flag dir error = %v", err)
	}
	retryDone := make(chan error, 1)
	go func() { retryDone <- recycler.Run(context.Background()) }()
	recycler.RecordSuccess()
	select {
	case <-shutdown:
	case <-time.After(time.Second):
		t.Fatal("recycler did not retry after flag write failure")
	}
	if err := <-retryDone; err != nil {
		t.Fatalf("retry Run() error = %v", err)
	}
	if _, err := os.Stat(flagPath); err != nil {
		t.Fatalf("recycle flag missing after retry: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("recycle command marker missing after retry: %v", err)
	}
	if got := shutdowns.Load(); got != 1 {
		t.Fatalf("shutdown calls after retry = %d, want 1", got)
	}
}

func TestRecycleCancelDuringIdleWait_A8(t *testing.T) {
	flagPath := filepath.Join(t.TempDir(), ".recycle_requested")
	idleSeen := make(chan struct{}, 1)
	shutdown := make(chan struct{})
	recycler, err := NewRecycler(RecyclerOptions{
		Threshold: 1,
		FlagPath:  flagPath,
		Idle: func() bool {
			select {
			case idleSeen <- struct{}{}:
			default:
			}
			return false
		},
		PollInterval: 5 * time.Millisecond,
		Shutdown:     func() { close(shutdown) },
	})
	if err != nil {
		t.Fatalf("NewRecycler() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- recycler.Run(ctx) }()
	recycler.RecordSuccess()
	waitForClosed(t, idleSeen)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error after cancel = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run() did not stop after cancel")
	}
	select {
	case <-shutdown:
		t.Fatal("shutdown called after cancel during idle wait")
	default:
	}
	if _, err := os.Stat(flagPath); !os.IsNotExist(err) {
		t.Fatalf("flag written after cancel: err=%v", err)
	}
}

func TestEngineOnRotationSucceededAfterFinish_A8(t *testing.T) {
	store := newMemStore()
	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(context.Context) (string, error) { return "203.0.113.10", nil }),
		Pool: poolFunc(func(candidate, activeIP domain.IP) bool {
			return candidate != activeIP
		}),
	})
	callbackDone := make(chan string, 1)
	var engine *Engine
	engine = mustEngine(t, store, searcher, EngineOptions{
		OnRotationSucceeded: func() {
			callbackDone <- engine.CurrentRotationID()
		},
	})
	rot, err := engine.Trigger(context.Background(), domain.TriggerManual)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	if _, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second); err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	select {
	case id := <-callbackDone:
		if id != "" {
			t.Fatalf("CurrentRotationID() inside callback = %q, want empty after finish", id)
		}
	case <-time.After(time.Second):
		t.Fatal("OnRotationSucceeded callback not invoked")
	}
	if got := engine.CurrentRotationID(); got != "" {
		t.Fatalf("CurrentRotationID() after success = %q, want empty", got)
	}
}

func TestEngineOnRotationSucceededNotCalledOnFailure_A8(t *testing.T) {
	store := newMemStore()
	searcher := mustSearcher(t, SearchOptions{
		Egress: egressFunc(func(context.Context) (string, error) { return "203.0.113.9", nil }),
		Pool:   poolFunc(func(domain.IP, domain.IP) bool { return false }),
	})
	var calls atomic.Int32
	engine := mustEngine(t, store, searcher, EngineOptions{
		OnRotationSucceeded: func() { calls.Add(1) },
	})
	rot, err := engine.Trigger(context.Background(), domain.TriggerManual)
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	completed, err := engine.WaitForCompletion(context.Background(), rot.ID, time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusFailed {
		t.Fatalf("rotation status = %q, want failed", completed.Status)
	}
	time.Sleep(20 * time.Millisecond)
	if got := calls.Load(); got != 0 {
		t.Fatalf("OnRotationSucceeded calls on failure = %d, want 0", got)
	}
}

// Ensure Recycler.RecordSuccess never blocks even after threshold is reached.
func TestRecycleRecordSuccessNonBlocking_A8(t *testing.T) {
	flagPath := filepath.Join(t.TempDir(), ".recycle_requested")
	recycler, err := NewRecycler(RecyclerOptions{
		Threshold: 1,
		FlagPath:  flagPath,
		Idle:      func() bool { return false },
	})
	if err != nil {
		t.Fatalf("NewRecycler() error = %v", err)
	}
	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			recycler.RecordSuccess()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RecordSuccess blocked")
	}
}
