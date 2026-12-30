package rotation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"rotator/backend/internal/domain"
)

// Repo stores rotation jobs in SQLite.
type Repo struct {
	db *sql.DB
}

// NewRepo creates a rotation repository backed by db.
func NewRepo(db *sql.DB) (*Repo, error) {
	if db == nil {
		return nil, fmt.Errorf("rotation: db must not be nil")
	}
	return &Repo{db: db}, nil
}

// ListFilter narrows and pages rotation queries.
type ListFilter struct {
	Status  *domain.RotationStatus
	Trigger *domain.Trigger
	Limit   int
	Offset  int
}

// Insert adds a rotation job.
func (r *Repo) Insert(ctx context.Context, rot domain.Rotation) error {
	errorCode, errorMessage := errorValues(rot.Error)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO rotations (
			id, trigger, status, attempts, active_ip_before, active_ip_after,
			started_at, completed_at, note, error_code, error_message
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		rot.ID,
		string(rot.Trigger),
		string(rot.Status),
		rot.Attempts,
		ipValue(rot.ActiveIPBefore),
		ipValue(rot.ActiveIPAfter),
		rot.StartedAt.Unix(),
		completedAtValue(rot.CompletedAt),
		noteValue(rot.Note),
		errorCode,
		errorMessage,
	)
	if err != nil {
		return fmt.Errorf("insert rotation %q: %w", rot.ID, err)
	}
	return nil
}

// Update modifies a rotation job, returning ErrRotationNotFound if absent.
func (r *Repo) Update(ctx context.Context, rot domain.Rotation) error {
	errorCode, errorMessage := errorValues(rot.Error)
	result, err := r.db.ExecContext(ctx, `
		UPDATE rotations SET
			status = ?,
			attempts = ?,
			active_ip_before = ?,
			active_ip_after = ?,
			completed_at = ?,
			note = ?,
			error_code = ?,
			error_message = ?
		WHERE id = ?
	`,
		string(rot.Status),
		rot.Attempts,
		ipValue(rot.ActiveIPBefore),
		ipValue(rot.ActiveIPAfter),
		completedAtValue(rot.CompletedAt),
		noteValue(rot.Note),
		errorCode,
		errorMessage,
		rot.ID,
	)
	if err != nil {
		return fmt.Errorf("update rotation %q: %w", rot.ID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update rotation %q rows affected: %w", rot.ID, err)
	}
	if affected == 0 {
		return domain.ErrRotationNotFound
	}
	return nil
}

// Get loads one rotation job by ID.
func (r *Repo) Get(ctx context.Context, id string) (domain.Rotation, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT
			id, trigger, status, attempts, active_ip_before, active_ip_after,
			started_at, completed_at, note, error_code, error_message
		FROM rotations
		WHERE id = ?
	`, id)
	rot, err := scanRotation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Rotation{}, domain.ErrRotationNotFound
	}
	if err != nil {
		return domain.Rotation{}, fmt.Errorf("get rotation %q: %w", id, err)
	}
	return rot, nil
}

// List returns rotation jobs ordered newest first.
func (r *Repo) List(ctx context.Context, filter ListFilter) ([]domain.Rotation, error) {
	if filter.Status != nil && !filter.Status.Valid() {
		return nil, domain.ErrInvalidRotationStatus
	}
	if filter.Trigger != nil && !filter.Trigger.Valid() {
		return nil, domain.ErrInvalidTrigger
	}

	query := `
		SELECT
			id, trigger, status, attempts, active_ip_before, active_ip_after,
			started_at, completed_at, note, error_code, error_message
		FROM rotations
	`
	args := make([]any, 0, 4)
	where := ""
	if filter.Status != nil {
		where += " AND status = ?"
		args = append(args, string(*filter.Status))
	}
	if filter.Trigger != nil {
		where += " AND trigger = ?"
		args = append(args, string(*filter.Trigger))
	}
	if where != "" {
		query += " WHERE " + where[5:]
	}
	query += " ORDER BY started_at DESC, id DESC"
	if filter.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, filter.Limit)
		if filter.Offset > 0 {
			query += " OFFSET ?"
			args = append(args, filter.Offset)
		}
	} else if filter.Offset > 0 {
		query += " LIMIT -1 OFFSET ?"
		args = append(args, filter.Offset)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list rotations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	rotations := make([]domain.Rotation, 0)
	for rows.Next() {
		rot, err := scanRotation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan rotation: %w", err)
		}
		rotations = append(rotations, rot)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rotations: %w", err)
	}
	return rotations, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRotation(scanner rowScanner) (domain.Rotation, error) {
	var (
		id, triggerRaw, statusRaw string
		attempts                  int
		beforeRaw, afterRaw       sql.NullString
		startedAt                 int64
		completedAt               sql.NullInt64
		note                      sql.NullString
		errorCode                 sql.NullString
		errorMessage              sql.NullString
	)
	if err := scanner.Scan(
		&id, &triggerRaw, &statusRaw, &attempts, &beforeRaw, &afterRaw,
		&startedAt, &completedAt, &note, &errorCode, &errorMessage,
	); err != nil {
		return domain.Rotation{}, err
	}

	rot := domain.Rotation{
		ID:        id,
		Trigger:   domain.Trigger(triggerRaw),
		Status:    domain.RotationStatus(statusRaw),
		Attempts:  attempts,
		StartedAt: time.Unix(startedAt, 0).UTC(),
		Note:      note.String,
	}
	if beforeRaw.Valid {
		ip := domain.IP(beforeRaw.String)
		rot.ActiveIPBefore = &ip
	}
	if afterRaw.Valid {
		ip := domain.IP(afterRaw.String)
		rot.ActiveIPAfter = &ip
	}
	if completedAt.Valid {
		t := time.Unix(completedAt.Int64, 0).UTC()
		rot.CompletedAt = &t
	}
	if errorCode.Valid {
		rot.Error = &domain.RotationError{
			Code:    domain.RotationErrorCode(errorCode.String),
			Message: errorMessage.String,
		}
	}
	return rot, nil
}

func ipValue(ip *domain.IP) any {
	if ip == nil {
		return nil
	}
	return string(*ip)
}

func completedAtValue(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}

func noteValue(note string) any {
	if note == "" {
		return nil
	}
	return note
}

func errorValues(rotErr *domain.RotationError) (any, any) {
	if rotErr == nil {
		return nil, nil
	}
	return string(rotErr.Code), rotErr.Message
}
