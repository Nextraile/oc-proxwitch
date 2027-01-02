package main

import (
	"context"
	"testing"
	"time"
)

func TestRunDiscoverySignalsDoneAfterWorkerReturns(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	workerReturned := make(chan struct{})
	done := runDiscovery(ctx, func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		close(workerReturned)
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("discovery worker did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("discovery done channel did not close after worker returned")
	}
	select {
	case <-workerReturned:
	default:
		t.Fatal("discovery done channel closed before worker returned")
	}
}
