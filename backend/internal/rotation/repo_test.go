package rotation

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"rotator/backend/internal/domain"
)

func openRotationRepoDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	ddl, err := os.ReadFile(filepath.Join("..", "..", "migrations", "0002_rotations.sql"))
	if err != nil {
		t.Fatalf("read rotation migration error = %v", err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatalf("apply rotation migration error = %v", err)
	}
	return db
}

func TestRepoInsertGetUpdate(t *testing.T) {
	repo, err := NewRepo(openRotationRepoDB(t))
	if err != nil {
		t.Fatalf("NewRepo() error = %v", err)
	}
	ctx := context.Background()
	started := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	before := domain.IP("198.51.100.1")
	after := domain.IP("203.0.113.2")
	rot := domain.Rotation{
		ID:             "11111111-1111-4111-8111-111111111111",
		Trigger:        domain.TriggerManual,
		Status:         domain.RotationStatusSearching,
		Attempts:       2,
		ActiveIPBefore: &before,
		StartedAt:      started,
		Note:           "debugging suspect IP",
	}

	if err := repo.Insert(ctx, rot); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	got, err := repo.Get(ctx, rot.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.ID != rot.ID || got.Trigger != rot.Trigger || got.Status != rot.Status || got.Attempts != rot.Attempts {
		t.Fatalf("Get() = %+v, want %+v", got, rot)
	}
	if got.Note != rot.Note || !got.StartedAt.Equal(started) {
		t.Fatalf("Get() note/started = %q/%v, want %q/%v", got.Note, got.StartedAt, rot.Note, started)
	}
	if got.ActiveIPBefore == nil || *got.ActiveIPBefore != before {
		t.Fatalf("Get() ActiveIPBefore = %v, want %v", got.ActiveIPBefore, before)
	}
	if got.CompletedAt != nil || got.Error != nil {
		t.Fatalf("Get() completed/error = %v/%v, want nil/nil", got.CompletedAt, got.Error)
	}

	completed := started.Add(5 * time.Second)
	rot.Status = domain.RotationStatusFailed
	rot.Attempts = 3
	rot.ActiveIPAfter = &after
	rot.CompletedAt = &completed
	rot.Error = &domain.RotationError{
		Code:    domain.RotationErrorMaxAttemptsExhausted,
		Message: "no valid candidate",
	}
	if err := repo.Update(ctx, rot); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	got, err = repo.Get(ctx, rot.ID)
	if err != nil {
		t.Fatalf("Get() after Update error = %v", err)
	}
	if got.Status != rot.Status || got.Attempts != rot.Attempts {
		t.Fatalf("Get() after Update = %+v, want %+v", got, rot)
	}
	if got.ActiveIPAfter == nil || *got.ActiveIPAfter != after {
		t.Fatalf("Get() ActiveIPAfter = %v, want %v", got.ActiveIPAfter, after)
	}
	if got.CompletedAt == nil || !got.CompletedAt.Equal(completed) {
		t.Fatalf("Get() CompletedAt = %v, want %v", got.CompletedAt, completed)
	}
	if got.Error == nil || got.Error.Code != rot.Error.Code || got.Error.Message != rot.Error.Message {
		t.Fatalf("Get() Error = %+v, want %+v", got.Error, rot.Error)
	}
}

func TestRepoNotFound(t *testing.T) {
	repo, err := NewRepo(openRotationRepoDB(t))
	if err != nil {
		t.Fatalf("NewRepo() error = %v", err)
	}
	ctx := context.Background()

	if _, err := repo.Get(ctx, "missing"); !errors.Is(err, domain.ErrRotationNotFound) {
		t.Fatalf("Get() error = %v, want ErrRotationNotFound", err)
	}
	if err := repo.Update(ctx, domain.Rotation{ID: "missing"}); !errors.Is(err, domain.ErrRotationNotFound) {
		t.Fatalf("Update() error = %v, want ErrRotationNotFound", err)
	}
}

func TestRepoListFiltersAndPaging(t *testing.T) {
	repo, err := NewRepo(openRotationRepoDB(t))
	if err != nil {
		t.Fatalf("NewRepo() error = %v", err)
	}
	ctx := context.Background()
	started := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	rotations := []domain.Rotation{
		{
			ID:        "00000000-0000-4000-8000-000000000001",
			Trigger:   domain.TriggerManual,
			Status:    domain.RotationStatusSucceeded,
			StartedAt: started,
		},
		{
			ID:        "00000000-0000-4000-8000-000000000002",
			Trigger:   domain.TriggerReactive,
			Status:    domain.RotationStatusFailed,
			StartedAt: started.Add(time.Second),
		},
		{
			ID:        "00000000-0000-4000-8000-000000000003",
			Trigger:   domain.TriggerManual,
			Status:    domain.RotationStatusSearching,
			StartedAt: started.Add(2 * time.Second),
		},
	}
	for _, rot := range rotations {
		if err := repo.Insert(ctx, rot); err != nil {
			t.Fatalf("Insert(%s) error = %v", rot.ID, err)
		}
	}

	all, err := repo.List(ctx, ListFilter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("List() len = %d, want 3", len(all))
	}
	if all[0].ID != rotations[2].ID || all[1].ID != rotations[1].ID || all[2].ID != rotations[0].ID {
		t.Fatalf("List() order = [%s %s %s], want newest first", all[0].ID, all[1].ID, all[2].ID)
	}

	manual := domain.TriggerManual
	manualOnly, err := repo.List(ctx, ListFilter{Trigger: &manual})
	if err != nil {
		t.Fatalf("List(trigger) error = %v", err)
	}
	if len(manualOnly) != 2 || manualOnly[0].ID != rotations[2].ID || manualOnly[1].ID != rotations[0].ID {
		t.Fatalf("List(trigger) = %+v, want manual rotations newest first", manualOnly)
	}

	failed := domain.RotationStatusFailed
	failedOnly, err := repo.List(ctx, ListFilter{Status: &failed})
	if err != nil {
		t.Fatalf("List(status) error = %v", err)
	}
	if len(failedOnly) != 1 || failedOnly[0].ID != rotations[1].ID {
		t.Fatalf("List(status) = %+v, want failed rotation", failedOnly)
	}

	paged, err := repo.List(ctx, ListFilter{Limit: 1, Offset: 1})
	if err != nil {
		t.Fatalf("List(limit/offset) error = %v", err)
	}
	if len(paged) != 1 || paged[0].ID != rotations[1].ID {
		t.Fatalf("List(limit/offset) = %+v, want rotation %s", paged, rotations[1].ID)
	}

	invalidStatus := domain.RotationStatus("unknown")
	if _, err := repo.List(ctx, ListFilter{Status: &invalidStatus}); !errors.Is(err, domain.ErrInvalidRotationStatus) {
		t.Fatalf("List(invalid status) error = %v, want ErrInvalidRotationStatus", err)
	}
	invalidTrigger := domain.Trigger("periodic")
	if _, err := repo.List(ctx, ListFilter{Trigger: &invalidTrigger}); !errors.Is(err, domain.ErrInvalidTrigger) {
		t.Fatalf("List(invalid trigger) error = %v, want ErrInvalidTrigger", err)
	}
}
