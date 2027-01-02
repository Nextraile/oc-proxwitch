package rotation

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const defaultRecycleIdlePoll = 50 * time.Millisecond

// RecyclerOptions configures experimental idle machine-id recycling.
type RecyclerOptions struct {
	Threshold    int
	FlagPath     string
	Command      string
	Idle         func() bool
	Shutdown     func()
	PollInterval time.Duration
}

// Recycler counts successful rotations and, at the threshold, requests recycle
// only once every tracked stream, in-flight request, and rotation is idle.
type Recycler struct {
	threshold    int
	flagPath     string
	command      string
	idle         func() bool
	shutdown     func()
	pollInterval time.Duration

	successes   atomic.Int64
	triggered   atomic.Bool
	trigger     chan struct{}
	shutdownOne sync.Once
}

// NewRecycler creates an opt-in recycler. Disabled callers must not create one.
func NewRecycler(opts RecyclerOptions) (*Recycler, error) {
	if opts.Threshold <= 0 {
		return nil, fmt.Errorf("rotation: recycle threshold must be positive")
	}
	if strings.TrimSpace(opts.FlagPath) == "" {
		return nil, fmt.Errorf("rotation: recycle flag path is required")
	}
	idle := opts.Idle
	if idle == nil {
		idle = func() bool { return true }
	}
	poll := opts.PollInterval
	if poll <= 0 {
		poll = defaultRecycleIdlePoll
	}
	return &Recycler{
		threshold:    opts.Threshold,
		flagPath:     opts.FlagPath,
		command:      opts.Command,
		idle:         idle,
		shutdown:     opts.Shutdown,
		pollInterval: poll,
		trigger:      make(chan struct{}, 1),
	}, nil
}

// RecordSuccess records one successful rotation. It is non-blocking and safe
// to call from the rotation completion callback.
func (r *Recycler) RecordSuccess() {
	if r == nil {
		return
	}
	if r.successes.Add(1) < int64(r.threshold) {
		return
	}
	select {
	case r.trigger <- struct{}{}:
	default:
	}
}

// Run waits for the threshold to be reached, then waits until idle, writes the
// recycle flag, runs the optional command, and invokes the shutdown callback.
func (r *Recycler) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.trigger:
			if r.successes.Load() < int64(r.threshold) {
				continue
			}
			if !r.triggered.CompareAndSwap(false, true) {
				return nil
			}
			if err := r.waitIdle(ctx); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			if flagErr := writeRecycleFlag(r.flagPath); flagErr != nil {
				r.triggered.Store(false)
				return flagErr
			}
			var cmdErr error
			if strings.TrimSpace(r.command) != "" {
				cmdErr = runRecycleCommand(ctx, r.command)
			}
			r.shutdownOne.Do(func() {
				if r.shutdown != nil {
					r.shutdown()
				}
			})
			return cmdErr
		}
	}
}

func (r *Recycler) waitIdle(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.idle() {
		return nil
	}
	ticker := time.NewTicker(r.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if r.idle() {
				return nil
			}
		}
	}
}

func writeRecycleFlag(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("rotation: create recycle flag directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".recycle_requested.*")
	if err != nil {
		return fmt.Errorf("rotation: create recycle flag temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.WriteString(time.Now().UTC().Format(time.RFC3339Nano) + "\n"); err != nil {
		cleanup()
		return fmt.Errorf("rotation: write recycle flag: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("rotation: close recycle flag: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("rotation: install recycle flag: %w", err)
	}
	return nil
}

func runRecycleCommand(ctx context.Context, command string) error {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	out, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(out))
		if message != "" {
			return fmt.Errorf("rotation: recycle command failed: %w: %s", err, message)
		}
		return fmt.Errorf("rotation: recycle command failed: %w", err)
	}
	return nil
}
