package warp

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"rotator/backend/internal/egress"
)

// IPLookup returns the current public egress IP.
type IPLookup func(ctx context.Context) (string, error)

// Provider rotates the WARP egress IP using a configured warp-cli command sequence.
type Provider struct {
	command string
	lookup  IPLookup
}

// New creates a WARP egress provider.
func New(command string, lookup IPLookup) *Provider {
	return &Provider{command: command, lookup: lookup}
}

// Name returns the provider name.
func (p *Provider) Name() string {
	return "warp"
}

// Obtain rotates the WARP IP and verifies it changed.
func (p *Provider) Obtain(ctx context.Context) (string, error) {
	if strings.TrimSpace(p.command) == "" {
		return "", fmt.Errorf("warp: rotate command is empty")
	}
	if p.lookup == nil {
		return "", fmt.Errorf("warp: ip lookup is required")
	}

	before, err := p.lookup(ctx)
	if err != nil {
		return "", fmt.Errorf("warp: lookup ip before rotate: %w", err)
	}
	before = strings.TrimSpace(before)
	if before == "" {
		return "", fmt.Errorf("warp: lookup returned empty ip before rotate")
	}

	cmd := exec.CommandContext(ctx, "sh", "-c", p.command)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("warp: run rotate command: %w: %s", err, strings.TrimSpace(string(output)))
	}

	after, err := p.lookup(ctx)
	if err != nil {
		return "", fmt.Errorf("warp: lookup ip after rotate: %w", err)
	}
	after = strings.TrimSpace(after)
	if after == "" {
		return "", fmt.Errorf("warp: lookup returned empty ip after rotate")
	}
	if after == before {
		return "", fmt.Errorf("%w: before=%s after=%s", egress.ErrIPUnchanged, before, after)
	}
	return after, nil
}
