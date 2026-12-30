package pool

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"rotator/backend/internal/domain"
)

type repo struct {
	db *sql.DB
}

func (r *repo) upsert(ctx context.Context, entry domain.BurnedIP) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO burned_ips (ip, reason, burned_at, expires_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(ip) DO UPDATE SET
			reason = excluded.reason,
			burned_at = excluded.burned_at,
			expires_at = excluded.expires_at
	`, string(entry.IP), string(entry.Reason), entry.BurnedAt.Unix(), entry.ExpiresAt.Unix())
	if err != nil {
		return fmt.Errorf("upsert burned ip %q: %w", entry.IP, err)
	}
	return nil
}

func (r *repo) isBurned(ctx context.Context, ip domain.IP, now time.Time) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx, `
		SELECT 1 FROM burned_ips
		WHERE ip = ? AND expires_at > ?
		LIMIT 1
	`, string(ip), now.Unix()).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check burned ip %q: %w", ip, err)
	}
	return true, nil
}

func (r *repo) list(ctx context.Context, now time.Time, reason *domain.BurnReason) ([]domain.BurnedIP, error) {
	query := `
		SELECT ip, reason, burned_at, expires_at
		FROM burned_ips
		WHERE expires_at > ?
	`
	args := []any{now.Unix()}
	if reason != nil {
		query += " AND reason = ?"
		args = append(args, string(*reason))
	}
	query += " ORDER BY burned_at DESC, ip ASC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list burned ips: %w", err)
	}
	defer func() { _ = rows.Close() }()

	entries := make([]domain.BurnedIP, 0)
	for rows.Next() {
		var ip, reasonRaw string
		var burnedAt, expiresAt int64
		if err := rows.Scan(&ip, &reasonRaw, &burnedAt, &expiresAt); err != nil {
			return nil, fmt.Errorf("scan burned ip: %w", err)
		}
		entries = append(entries, domain.BurnedIP{
			IP:        domain.IP(ip),
			Reason:    domain.BurnReason(reasonRaw),
			BurnedAt:  time.Unix(burnedAt, 0).UTC(),
			ExpiresAt: time.Unix(expiresAt, 0).UTC(),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate burned ips: %w", err)
	}
	return entries, nil
}

func (r *repo) delete(ctx context.Context, ip domain.IP) (bool, error) {
	result, err := r.db.ExecContext(ctx, `DELETE FROM burned_ips WHERE ip = ?`, string(ip))
	if err != nil {
		return false, fmt.Errorf("delete burned ip %q: %w", ip, err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("delete burned ip %q rows affected: %w", ip, err)
	}
	return n > 0, nil
}

func (r *repo) deleteByReason(ctx context.Context, reason domain.BurnReason) (int64, error) {
	result, err := r.db.ExecContext(ctx, `DELETE FROM burned_ips WHERE reason = ?`, string(reason))
	if err != nil {
		return 0, fmt.Errorf("delete burned ips by reason %q: %w", reason, err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete burned ips by reason %q rows affected: %w", reason, err)
	}
	return n, nil
}

func (r *repo) deleteAll(ctx context.Context) (int64, error) {
	result, err := r.db.ExecContext(ctx, `DELETE FROM burned_ips`)
	if err != nil {
		return 0, fmt.Errorf("delete all burned ips: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete all burned ips rows affected: %w", err)
	}
	return n, nil
}

func (r *repo) deleteExpired(ctx context.Context, now time.Time) (int64, error) {
	result, err := r.db.ExecContext(ctx, `DELETE FROM burned_ips WHERE expires_at <= ?`, now.Unix())
	if err != nil {
		return 0, fmt.Errorf("delete expired burned ips: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete expired burned ips rows affected: %w", err)
	}
	return n, nil
}
