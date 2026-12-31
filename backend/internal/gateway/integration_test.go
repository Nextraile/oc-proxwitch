package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/rotation"
)

type memRotationStore struct {
	mu   sync.Mutex
	rots map[string]domain.Rotation
}

func newMemRotationStore() *memRotationStore {
	return &memRotationStore{rots: make(map[string]domain.Rotation)}
}

func (s *memRotationStore) Insert(_ context.Context, rot domain.Rotation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rots[rot.ID] = rot
	return nil
}

func (s *memRotationStore) Update(_ context.Context, rot domain.Rotation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rots[rot.ID] = rot
	return nil
}

func (s *memRotationStore) Get(_ context.Context, id string) (domain.Rotation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rot, ok := s.rots[id]
	if !ok {
		return domain.Rotation{}, fmt.Errorf("rotation %s not found", id)
	}
	return rot, nil
}

type integrationBurner struct {
	mu    sync.Mutex
	calls []burnRecord
}

func (b *integrationBurner) Burn(_ context.Context, ip domain.IP, reason domain.BurnReason) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls = append(b.calls, burnRecord{ip: string(ip), reason: reason})
	return nil
}

func (b *integrationBurner) snapshot() []burnRecord {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]burnRecord, len(b.calls))
	copy(out, b.calls)
	return out
}

func (b *integrationBurner) isBurned(ip domain.IP) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, call := range b.calls {
		if domain.IP(call.ip) == ip {
			return true
		}
	}
	return false
}

type burnerPool struct {
	burner *integrationBurner
}

func (p *burnerPool) IsEligible(candidate, activeIP domain.IP) bool {
	return candidate != activeIP && !p.burner.isBurned(candidate)
}

type sequenceEgress struct {
	mu     sync.Mutex
	leases []rotation.Lease
	next   int
}

func (e *sequenceEgress) Acquire(_ context.Context) (rotation.Lease, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.next >= len(e.leases) {
		return rotation.Lease{}, errors.New("no more test leases")
	}
	lease := e.leases[e.next]
	e.next++
	return lease, nil
}

func TestGatewayEndToEnd429RotationThen200_R19(t *testing.T) {
	first, firstRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"quota"}`))
	})
	second, secondRec := startBackend(t, func(w http.ResponseWriter, _ recordedRequest, _ int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"second"}`))
	})

	burner := &integrationBurner{}
	searcher, err := rotation.NewSearcher(rotation.SearchOptions{
		Egress: &sequenceEgress{leases: []rotation.Lease{
			leaseForServer(t, "203.0.113.1", first),
			leaseForServer(t, "203.0.113.2", second),
		}},
		Pool:        &burnerPool{burner: burner},
		MaxAttempts: 5,
		MinInterval: 0,
	})
	if err != nil {
		t.Fatalf("NewSearcher() error = %v", err)
	}
	engine, err := rotation.NewEngine(newMemRotationStore(), searcher, rotation.EngineOptions{
		Burner: burner,
	})
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	if _, err := engine.Trigger(context.Background(), domain.TriggerManual); err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	initial, err := engine.WaitForLease(context.Background(), time.Second)
	if err != nil {
		t.Fatalf("initial WaitForLease() error = %v", err)
	}
	if initial.IP != "203.0.113.1" {
		t.Fatalf("initial lease IP = %q, want 203.0.113.1", initial.IP)
	}

	gw, err := New(engine, Options{
		Upstream:            testUpstreamOptions(),
		MaxRetries:          3,
		ProbeThresholdBytes: 1 << 20,
		MaxRetryBodyBytes:   1 << 20,
		RotationWaitMax:     2 * time.Second,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
		strings.NewReader(`{"model":"big-pickle","messages":[{"role":"user","content":"hello"}],"stream":false}`))
	gw.ServeHTTP(res, req)

	if res.Code != http.StatusOK || res.Body.String() != `{"id":"second"}` {
		t.Fatalf("response = %d %q, want 200 from second IP", res.Code, res.Body.String())
	}
	burns := burner.snapshot()
	if len(burns) != 1 || burns[0].ip != "203.0.113.1" || burns[0].reason != domain.BurnReasonQuotaExceeded {
		t.Fatalf("burn list = %+v, want single quota_exceeded burn for 203.0.113.1", burns)
	}
	active := engine.ActiveIP()
	if active == nil || string(*active) != "203.0.113.2" {
		t.Fatalf("active IP = %v, want 203.0.113.2", active)
	}
	if got := len(firstRec.requests()); got != 1 {
		t.Fatalf("first backend requests = %d, want 1", got)
	}
	if got := len(secondRec.requests()); got != 1 {
		t.Fatalf("second backend requests = %d, want 1", got)
	}
}
