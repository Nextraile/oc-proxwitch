package pool

import (
	"context"

	"rotator/backend/internal/domain"
)

// Selector decides whether a candidate IP is eligible under R2.
type Selector struct {
	registry *Registry
}

// NewSelector creates a selector backed by the burn registry.
func NewSelector(registry *Registry) *Selector {
	return &Selector{registry: registry}
}

// IsEligible reports whether candidate is neither burned nor equal to activeIP.
// On a burn-list lookup error it fails closed, treating the candidate as invalid.
func (s *Selector) IsEligible(candidate, activeIP domain.IP) bool {
	if candidate == activeIP {
		return false
	}
	if s == nil || s.registry == nil {
		return false
	}
	burned, err := s.registry.IsBurned(context.Background(), candidate)
	if err != nil {
		return false
	}
	return !burned
}
