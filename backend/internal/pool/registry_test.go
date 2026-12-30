package pool

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/storage/sqlite"
)

func openPoolTestDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	db, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open() error = %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	migrationsDir := filepath.Join("..", "..", "migrations")
	if err := sqlite.Migrate(context.Background(), db, migrationsDir); err != nil {
		t.Fatalf("sqlite.Migrate() error = %v", err)
	}
	return db, migrationsDir
}

func fixedClock(start time.Time) (func() time.Time, func(time.Duration)) {
	current := start
	return func() time.Time { return current }, func(delta time.Duration) { current = current.Add(delta) }
}

func TestRegistryBurnAndIsBurned_R8(t *testing.T) {
	db, _ := openPoolTestDB(t)
	now, advance := fixedClock(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	reg, err := NewRegistry(db, Options{Now: now})
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	ctx := context.Background()

	if err := reg.Burn(ctx, "203.0.113.1", domain.BurnReasonQuotaExceeded); err != nil {
		t.Fatalf("Burn() error = %v", err)
	}
	burned, err := reg.IsBurned(ctx, "203.0.113.1")
	if err != nil {
		t.Fatalf("IsBurned() error = %v", err)
	}
	if !burned {
		t.Fatal("IsBurned() = false, want true")
	}

	advance(domain.BurnReasonQuotaExceeded.TTL())
	burned, err = reg.IsBurned(ctx, "203.0.113.1")
	if err != nil {
		t.Fatalf("IsBurned() after expiry error = %v", err)
	}
	if burned {
		t.Fatal("IsBurned() after TTL = true, want false")
	}

	if err := reg.Burn(ctx, "203.0.113.2", domain.BurnReason("invalid")); !errors.Is(err, domain.ErrInvalidBurnReason) {
		t.Fatalf("Burn(invalid reason) error = %v, want ErrInvalidBurnReason", err)
	}
}

func TestRegistryUsesDefaultTTLs_R7(t *testing.T) {
	db, _ := openPoolTestDB(t)
	nowTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	reg, err := NewRegistry(db, Options{Now: func() time.Time { return nowTime }})
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	ctx := context.Background()

	for _, reason := range []domain.BurnReason{
		domain.BurnReasonQuotaExceeded,
		domain.BurnReasonConnectionFailed,
		domain.BurnReasonTLSFailed,
		domain.BurnReasonTimeout,
		domain.BurnReasonManual,
	} {
		ip := domain.IP("ip-" + string(reason))
		if err := reg.Burn(ctx, ip, reason); err != nil {
			t.Fatalf("Burn(%s) error = %v", reason, err)
		}
		filterReason := reason
		entries, err := reg.List(ctx, Filter{Reason: &filterReason})
		if err != nil {
			t.Fatalf("List(%s) error = %v", reason, err)
		}
		if len(entries) != 1 {
			t.Fatalf("List(%s) length = %d, want 1", reason, len(entries))
		}
		wantExpires := nowTime.Add(reason.TTL())
		if !entries[0].ExpiresAt.Equal(wantExpires) {
			t.Errorf("%s ExpiresAt = %v, want %v", reason, entries[0].ExpiresAt, wantExpires)
		}
	}
}

func TestRegistryListExcludesExpired_R9(t *testing.T) {
	db, _ := openPoolTestDB(t)
	now, advance := fixedClock(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	reg, err := NewRegistry(db, Options{Now: now})
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	ctx := context.Background()

	if err := reg.Burn(ctx, "203.0.113.10", domain.BurnReasonQuotaExceeded); err != nil {
		t.Fatalf("Burn(quota) error = %v", err)
	}
	if err := reg.Burn(ctx, "203.0.113.11", domain.BurnReasonTimeout); err != nil {
		t.Fatalf("Burn(timeout) error = %v", err)
	}
	advance(domain.BurnReasonTimeout.TTL() + time.Second)

	entries, err := reg.List(ctx, Filter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(entries) != 1 || entries[0].IP != "203.0.113.10" {
		t.Fatalf("List() = %+v, want only unexpired quota entry", entries)
	}

	timeout := domain.BurnReasonTimeout
	entries, err = reg.List(ctx, Filter{Reason: &timeout})
	if err != nil {
		t.Fatalf("List(timeout) error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("List(timeout) length = %d, want 0", len(entries))
	}
}

func TestRegistryManualPurgeBeforeTTL_R10(t *testing.T) {
	db, _ := openPoolTestDB(t)
	nowTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	reg, err := NewRegistry(db, Options{Now: func() time.Time { return nowTime }})
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	ctx := context.Background()

	if err := reg.Burn(ctx, "203.0.113.20", domain.BurnReasonQuotaExceeded); err != nil {
		t.Fatalf("Burn(20) error = %v", err)
	}
	if err := reg.Burn(ctx, "203.0.113.21", domain.BurnReasonTimeout); err != nil {
		t.Fatalf("Burn(21) error = %v", err)
	}
	if err := reg.Burn(ctx, "203.0.113.22", domain.BurnReasonTimeout); err != nil {
		t.Fatalf("Burn(22) error = %v", err)
	}

	if err := reg.Purge(ctx, "203.0.113.20"); err != nil {
		t.Fatalf("Purge() error = %v", err)
	}
	if burned, err := reg.IsBurned(ctx, "203.0.113.20"); err != nil || burned {
		t.Fatalf("IsBurned(purged) = %v, %v; want false, nil", burned, err)
	}
	if err := reg.Purge(ctx, "203.0.113.20"); !errors.Is(err, domain.ErrBurnedIPNotFound) {
		t.Fatalf("Purge(missing) error = %v, want ErrBurnedIPNotFound", err)
	}

	n, err := reg.PurgeByReason(ctx, domain.BurnReasonTimeout)
	if err != nil {
		t.Fatalf("PurgeByReason() error = %v", err)
	}
	if n != 2 {
		t.Fatalf("PurgeByReason() = %d, want 2", n)
	}
	entries, err := reg.List(ctx, Filter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("List() after purge = %+v, want empty", entries)
	}

	if err := reg.Burn(ctx, "203.0.113.23", domain.BurnReasonManual); err != nil {
		t.Fatalf("Burn(23) error = %v", err)
	}
	n, err = reg.PurgeAll(ctx)
	if err != nil {
		t.Fatalf("PurgeAll() error = %v", err)
	}
	if n != 1 {
		t.Fatalf("PurgeAll() = %d, want 1", n)
	}
}

func TestRegistryPurgeExpired(t *testing.T) {
	db, _ := openPoolTestDB(t)
	now, advance := fixedClock(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	reg, err := NewRegistry(db, Options{
		TTLs: map[domain.BurnReason]time.Duration{
			domain.BurnReasonQuotaExceeded: time.Second,
		},
		Now: now,
	})
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	ctx := context.Background()

	if err := reg.Burn(ctx, "203.0.113.30", domain.BurnReasonQuotaExceeded); err != nil {
		t.Fatalf("Burn() error = %v", err)
	}
	advance(2 * time.Second)

	n, err := reg.PurgeExpired(ctx)
	if err != nil {
		t.Fatalf("PurgeExpired() error = %v", err)
	}
	if n != 1 {
		t.Fatalf("PurgeExpired() = %d, want 1", n)
	}
	assertRawBurnedCount(t, db, 0)
}

func TestRegistryAutoPurgeTicker(t *testing.T) {
	db, _ := openPoolTestDB(t)
	now, advance := fixedClock(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	reg, err := NewRegistry(db, Options{
		PurgeInterval: 5 * time.Millisecond,
		Now:           now,
	})
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	ctx := context.Background()

	if err := reg.Burn(ctx, "203.0.113.40", domain.BurnReasonTimeout); err != nil {
		t.Fatalf("Burn() error = %v", err)
	}
	advance(domain.BurnReasonTimeout.TTL() + time.Second)
	reg.Start(ctx)
	defer reg.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if rawBurnedCount(t, db) == 0 {
			reg.Stop()
			reg.Stop()
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("auto-purge ticker did not delete expired burned IP")
}

func assertRawBurnedCount(t *testing.T, db *sql.DB, want int) {
	t.Helper()
	if got := rawBurnedCount(t, db); got != want {
		t.Fatalf("raw burned_ips count = %d, want %d", got, want)
	}
}

func rawBurnedCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM burned_ips`).Scan(&count); err != nil {
		t.Fatalf("count burned_ips error = %v", err)
	}
	return count
}
