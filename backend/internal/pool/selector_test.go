package pool

import (
	"context"
	"testing"
	"time"

	"rotator/backend/internal/domain"
)

func TestSelectorRejectsBurnedAndActiveCandidate_R2(t *testing.T) {
	db, _ := openPoolTestDB(t)
	now, advance := fixedClock(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	reg, err := NewRegistry(db, Options{Now: now})
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	ctx := context.Background()

	if err := reg.Burn(ctx, "203.0.113.50", domain.BurnReasonQuotaExceeded); err != nil {
		t.Fatalf("Burn() error = %v", err)
	}
	selector := NewSelector(reg)

	if selector.IsEligible("203.0.113.50", "203.0.113.51") {
		t.Fatal("IsEligible(burned candidate) = true, want false")
	}
	if selector.IsEligible("203.0.113.51", "203.0.113.51") {
		t.Fatal("IsEligible(same as active) = true, want false")
	}
	if !selector.IsEligible("203.0.113.52", "203.0.113.51") {
		t.Fatal("IsEligible(valid candidate) = false, want true")
	}

	advance(domain.BurnReasonQuotaExceeded.TTL() + time.Second)
	if !selector.IsEligible("203.0.113.50", "203.0.113.51") {
		t.Fatal("IsEligible(expired burn) = false, want true")
	}
}

func TestSelectorVariableTTL(t *testing.T) {
	db, _ := openPoolTestDB(t)
	now, advance := fixedClock(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	reg, err := NewRegistry(db, Options{Now: now})
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	ctx := context.Background()
	selector := NewSelector(reg)

	if err := reg.Burn(ctx, "203.0.113.60", domain.BurnReasonQuotaExceeded); err != nil {
		t.Fatalf("Burn(quota) error = %v", err)
	}
	if err := reg.Burn(ctx, "203.0.113.61", domain.BurnReasonTimeout); err != nil {
		t.Fatalf("Burn(timeout) error = %v", err)
	}
	advance(domain.BurnReasonTimeout.TTL() + time.Second)

	if !selector.IsEligible("203.0.113.61", "203.0.113.62") {
		t.Fatal("timeout candidate should be eligible after its TTL")
	}
	if selector.IsEligible("203.0.113.60", "203.0.113.62") {
		t.Fatal("quota candidate should still be burned after 2m")
	}
}
