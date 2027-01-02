package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/rotation"
)

type blockingEngine struct {
	started chan struct{}
	release chan struct{}
}

func newBlockingEngine() *blockingEngine {
	return &blockingEngine{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}
}

func (e *blockingEngine) WaitForLease(ctx context.Context, _ time.Duration) (rotation.Lease, error) {
	select {
	case e.started <- struct{}{}:
	default:
	}
	select {
	case <-e.release:
		return rotation.Lease{}, rotation.ErrNoLease
	case <-ctx.Done():
		return rotation.Lease{}, ctx.Err()
	}
}

func (e *blockingEngine) BurnAndRotateAsync(context.Context, string, domain.BurnReason) error {
	return nil
}

func (e *blockingEngine) StreamStarted()  {}
func (e *blockingEngine) StreamFinished() {}

type panickingEngine struct{}

func (panickingEngine) WaitForLease(context.Context, time.Duration) (rotation.Lease, error) {
	panic("boom")
}

func (panickingEngine) BurnAndRotateAsync(context.Context, string, domain.BurnReason) error {
	return nil
}

func (panickingEngine) StreamStarted()  {}
func (panickingEngine) StreamFinished() {}

func TestGatewayInFlightTracksRequestsAndPanics_A8(t *testing.T) {
	engine := newBlockingEngine()
	gw, err := New(engine, Options{Upstream: testUpstreamOptions(), Logger: quietLogger()})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"m"}`))
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		gw.ServeHTTP(rec, req)
	}()
	select {
	case <-engine.started:
	case <-time.After(time.Second):
		t.Fatal("request did not reach WaitForLease")
	}
	if got := gw.InFlight(); got != 1 {
		t.Fatalf("InFlight() during request = %d, want 1", got)
	}
	close(engine.release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("request did not finish")
	}
	if got := gw.InFlight(); got != 0 {
		t.Fatalf("InFlight() after request = %d, want 0", got)
	}

	panicGateway, err := New(panickingEngine{}, Options{Upstream: testUpstreamOptions(), Logger: quietLogger()})
	if err != nil {
		t.Fatalf("New() panic gateway error = %v", err)
	}
	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("expected panic from engine")
			}
		}()
		panicGateway.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"m"}`)))
	}()
	if got := panicGateway.InFlight(); got != 0 {
		t.Fatalf("InFlight() after panic = %d, want 0", got)
	}
}

func TestGatewayInFlightBlocksRecycle_A8(t *testing.T) {
	engine := newBlockingEngine()
	gw, err := New(engine, Options{Upstream: testUpstreamOptions(), Logger: quietLogger()})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"m"}`))
	rec := httptest.NewRecorder()
	requestDone := make(chan struct{})
	go func() {
		defer close(requestDone)
		gw.ServeHTTP(rec, req)
	}()
	select {
	case <-engine.started:
	case <-time.After(time.Second):
		t.Fatal("request did not reach WaitForLease")
	}

	flagPath := filepath.Join(t.TempDir(), ".recycle_requested")
	idleSeen := make(chan struct{}, 1)
	shutdown := make(chan struct{})
	recycler, err := rotation.NewRecycler(rotation.RecyclerOptions{
		Threshold: 1,
		FlagPath:  flagPath,
		Idle: func() bool {
			select {
			case idleSeen <- struct{}{}:
			default:
			}
			return gw.InFlight() == 0
		},
		PollInterval: 5 * time.Millisecond,
		Shutdown:     func() { close(shutdown) },
	})
	if err != nil {
		t.Fatalf("NewRecycler() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- recycler.Run(ctx) }()
	recycler.RecordSuccess()
	select {
	case <-idleSeen:
	case <-time.After(time.Second):
		t.Fatal("recycler did not check idle")
	}
	if _, err := os.Stat(flagPath); !os.IsNotExist(err) {
		t.Fatalf("flag written while request in flight: err=%v", err)
	}
	select {
	case <-shutdown:
		t.Fatal("shutdown called while request in flight")
	default:
	}

	close(engine.release)
	select {
	case <-requestDone:
	case <-time.After(time.Second):
		t.Fatal("request did not finish")
	}
	select {
	case <-shutdown:
	case <-time.After(2 * time.Second):
		t.Fatal("recycler did not shut down after request finished")
	}
	if err := <-runDone; err != nil {
		t.Fatalf("Recycler.Run() error = %v", err)
	}
	if _, err := os.Stat(flagPath); err != nil {
		t.Fatalf("recycle flag missing after idle: %v", err)
	}
}
