package pool

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"rotator/backend/internal/domain"
)

// Filter narrows the burn list returned by Registry.List.
type Filter struct {
	Reason *domain.BurnReason
}

// Options configures a Registry.
type Options struct {
	TTLs          map[domain.BurnReason]time.Duration
	PurgeInterval time.Duration
	Now           func() time.Time
}

// Registry owns the burn list, its TTL logic, and automatic expiration.
type Registry struct {
	repo          *repo
	ttls          map[domain.BurnReason]time.Duration
	purgeInterval time.Duration
	now           func() time.Time

	mu      sync.Mutex
	started bool
	stopCh  chan struct{}
	wg      sync.WaitGroup
}

// NewRegistry creates a burn list backed by db.
func NewRegistry(db *sql.DB, opts Options) (*Registry, error) {
	if db == nil {
		return nil, fmt.Errorf("pool: db must not be nil")
	}
	purgeInterval := opts.PurgeInterval
	if purgeInterval <= 0 {
		purgeInterval = 60 * time.Second
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	reasons := []domain.BurnReason{
		domain.BurnReasonQuotaExceeded,
		domain.BurnReasonConnectionFailed,
		domain.BurnReasonTLSFailed,
		domain.BurnReasonTimeout,
		domain.BurnReasonManual,
	}
	ttls := make(map[domain.BurnReason]time.Duration, len(reasons))
	for _, reason := range reasons {
		ttl := reason.TTL()
		if override, ok := opts.TTLs[reason]; ok && override > 0 {
			ttl = override
		}
		ttls[reason] = ttl
	}
	return &Registry{
		repo:          &repo{db: db},
		ttls:          ttls,
		purgeInterval: purgeInterval,
		now:           now,
	}, nil
}

// Burn adds or refreshes an IP in the burn list using the reason's TTL.
func (r *Registry) Burn(ctx context.Context, ip domain.IP, reason domain.BurnReason) error {
	if !reason.Valid() {
		return domain.ErrInvalidBurnReason
	}
	now := r.now().UTC()
	ttl := r.ttls[reason]
	return r.repo.upsert(ctx, domain.BurnedIP{
		IP:        ip,
		Reason:    reason,
		BurnedAt:  now,
		ExpiresAt: now.Add(ttl),
	})
}

// IsBurned reports whether ip is currently burned and unexpired.
func (r *Registry) IsBurned(ctx context.Context, ip domain.IP) (bool, error) {
	return r.repo.isBurned(ctx, ip, r.now())
}

// Purge removes one IP from the burn list before its TTL expires.
func (r *Registry) Purge(ctx context.Context, ip domain.IP) error {
	deleted, err := r.repo.delete(ctx, ip)
	if err != nil {
		return err
	}
	if !deleted {
		return domain.ErrBurnedIPNotFound
	}
	return nil
}

// PurgeByReason removes all burn list entries with the given reason.
func (r *Registry) PurgeByReason(ctx context.Context, reason domain.BurnReason) (int64, error) {
	if !reason.Valid() {
		return 0, domain.ErrInvalidBurnReason
	}
	return r.repo.deleteByReason(ctx, reason)
}

// PurgeAll removes every entry from the burn list.
func (r *Registry) PurgeAll(ctx context.Context) (int64, error) {
	return r.repo.deleteAll(ctx)
}

// PurgeExpired removes entries whose TTL has expired.
func (r *Registry) PurgeExpired(ctx context.Context) (int64, error) {
	return r.repo.deleteExpired(ctx, r.now())
}

// List returns unexpired burn list entries, optionally filtered by reason.
func (r *Registry) List(ctx context.Context, filter Filter) ([]domain.BurnedIP, error) {
	if filter.Reason != nil && !filter.Reason.Valid() {
		return nil, domain.ErrInvalidBurnReason
	}
	return r.repo.list(ctx, r.now(), filter.Reason)
}

// Start launches the automatic expiration ticker.
func (r *Registry) Start(ctx context.Context) {
	r.mu.Lock()
	if r.started {
		r.mu.Unlock()
		return
	}
	stopCh := make(chan struct{})
	r.stopCh = stopCh
	r.started = true
	r.wg.Add(1)
	r.mu.Unlock()

	go func() {
		defer r.wg.Done()
		ticker := time.NewTicker(r.purgeInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopCh:
				return
			case <-ticker.C:
				_, _ = r.PurgeExpired(ctx)
			}
		}
	}()
}

// Stop stops the automatic expiration ticker and waits for it to exit.
func (r *Registry) Stop() {
	r.mu.Lock()
	if !r.started {
		r.mu.Unlock()
		return
	}
	stopCh := r.stopCh
	r.stopCh = nil
	r.started = false
	r.mu.Unlock()

	close(stopCh)
	r.wg.Wait()
}
