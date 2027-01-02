package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func migrationsDir() string {
	return filepath.Join("..", "..", "..", "migrations")
}

func openMigrated(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "rotator.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := Migrate(context.Background(), db, migrationsDir()); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	return db
}

func TestOpenCreatesParentDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "data", "rotator.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = db.Close() }()

	if err := db.Ping(); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
	if _, err := db.Exec("CREATE TABLE check_open (id INTEGER)"); err != nil {
		t.Fatalf("Exec() error = %v", err)
	}
}

func TestOpenInMemory(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:) error = %v", err)
	}
	defer func() { _ = db.Close() }()
	if err := db.Ping(); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
}

func TestMigrateCreatesExactSchema(t *testing.T) {
	db := openMigrated(t)

	burnedCols := tableColumns(t, db, "burned_ips")
	wantBurned := []column{
		{name: "ip", typ: "TEXT", notNull: 0, pk: 1},
		{name: "reason", typ: "TEXT", notNull: 1},
		{name: "burned_at", typ: "INTEGER", notNull: 1},
		{name: "expires_at", typ: "INTEGER", notNull: 1},
	}
	assertColumns(t, "burned_ips", burnedCols, wantBurned)

	rotationCols := tableColumns(t, db, "rotations")
	wantRotations := []column{
		{name: "id", typ: "TEXT", notNull: 0, pk: 1},
		{name: "trigger", typ: "TEXT", notNull: 1},
		{name: "status", typ: "TEXT", notNull: 1},
		{name: "attempts", typ: "INTEGER", notNull: 1, defaultVal: "0"},
		{name: "active_ip_before", typ: "TEXT", notNull: 0},
		{name: "active_ip_after", typ: "TEXT", notNull: 0},
		{name: "started_at", typ: "INTEGER", notNull: 1},
		{name: "completed_at", typ: "INTEGER", notNull: 0},
		{name: "note", typ: "TEXT", notNull: 0},
		{name: "error_code", typ: "TEXT", notNull: 0},
		{name: "error_message", typ: "TEXT", notNull: 0},
	}
	assertColumns(t, "rotations", rotationCols, wantRotations)

	catalogCols := tableColumns(t, db, "model_catalog")
	wantCatalog := []column{
		{name: "id", typ: "TEXT", notNull: 0, pk: 1},
		{name: "protocol", typ: "TEXT", notNull: 0},
		{name: "metadata_json", typ: "TEXT", notNull: 0},
		{name: "discovered_at", typ: "INTEGER", notNull: 0},
	}
	assertColumns(t, "model_catalog", catalogCols, wantCatalog)

	usageCols := tableColumns(t, db, "token_usage")
	wantUsage := []column{
		{name: "id", typ: "INTEGER", notNull: 0, pk: 1},
		{name: "ip", typ: "TEXT", notNull: 0},
		{name: "model", typ: "TEXT", notNull: 0},
		{name: "endpoint", typ: "TEXT", notNull: 0},
		{name: "prompt_tokens", typ: "INTEGER", notNull: 0},
		{name: "completion_tokens", typ: "INTEGER", notNull: 0},
		{name: "total_tokens", typ: "INTEGER", notNull: 0},
		{name: "duration_ms", typ: "INTEGER", notNull: 0},
		{name: "created_at", typ: "INTEGER", notNull: 0},
	}
	assertColumns(t, "token_usage", usageCols, wantUsage)

	assertIndexColumn(t, db, "burned_ips", "expires_at")
	assertIndexColumn(t, db, "rotations", "started_at")
	assertIndexColumn(t, db, "token_usage", "created_at")
}

func TestMigrateIdempotent(t *testing.T) {
	db := openMigrated(t)
	ctx := context.Background()

	if _, err := db.ExecContext(ctx,
		`INSERT INTO burned_ips (ip, reason, burned_at, expires_at) VALUES (?, ?, ?, ?)`,
		"203.0.113.1", "quota_exceeded", 100, 200,
	); err != nil {
		t.Fatalf("insert burned_ips error = %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO rotations (id, trigger, status, attempts, started_at) VALUES (?, ?, ?, ?, ?)`,
		"rot-1", "manual", "pending", 0, 100,
	); err != nil {
		t.Fatalf("insert rotations error = %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO model_catalog (id, protocol, metadata_json, discovered_at) VALUES (?, ?, ?, ?)`,
		"model-1", "openai", `{"id":"model-1"}`, 100,
	); err != nil {
		t.Fatalf("insert model_catalog error = %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO token_usage (ip, model, endpoint, prompt_tokens, completion_tokens, total_tokens, duration_ms, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"203.0.113.1", "model-1", "/v1/chat/completions", 10, 20, 30, 100, 100,
	); err != nil {
		t.Fatalf("insert token_usage error = %v", err)
	}

	if err := Migrate(ctx, db, migrationsDir()); err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}
	if err := Migrate(ctx, db, migrationsDir()); err != nil {
		t.Fatalf("third Migrate() error = %v", err)
	}

	var burnedCount, rotationCount, catalogCount, usageCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM burned_ips`).Scan(&burnedCount); err != nil {
		t.Fatalf("count burned_ips error = %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM rotations`).Scan(&rotationCount); err != nil {
		t.Fatalf("count rotations error = %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM model_catalog`).Scan(&catalogCount); err != nil {
		t.Fatalf("count model_catalog error = %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM token_usage`).Scan(&usageCount); err != nil {
		t.Fatalf("count token_usage error = %v", err)
	}
	if burnedCount != 1 || rotationCount != 1 || catalogCount != 1 || usageCount != 1 {
		t.Fatalf("row counts after re-migration = burned:%d rotations:%d model_catalog:%d token_usage:%d, want 1 each", burnedCount, rotationCount, catalogCount, usageCount)
	}
}

func TestWithTxCommitsAndRollsBack(t *testing.T) {
	db := openMigrated(t)
	ctx := context.Background()

	err := WithTx(ctx, db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO burned_ips (ip, reason, burned_at, expires_at) VALUES (?, ?, ?, ?)`,
			"203.0.113.2", "manual", 100, 200,
		)
		return err
	})
	if err != nil {
		t.Fatalf("WithTx commit error = %v", err)
	}

	var count int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM burned_ips WHERE ip = ?`, "203.0.113.2",
	).Scan(&count); err != nil {
		t.Fatalf("count committed row error = %v", err)
	}
	if count != 1 {
		t.Fatalf("committed row count = %d, want 1", count)
	}

	rollbackErr := errors.New("rollback sentinel")
	err = WithTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO burned_ips (ip, reason, burned_at, expires_at) VALUES (?, ?, ?, ?)`,
			"203.0.113.3", "timeout", 100, 200,
		); err != nil {
			return err
		}
		return rollbackErr
	})
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("WithTx rollback error = %v, want %v", err, rollbackErr)
	}

	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM burned_ips WHERE ip = ?`, "203.0.113.3",
	).Scan(&count); err != nil {
		t.Fatalf("count rolled-back row error = %v", err)
	}
	if count != 0 {
		t.Fatalf("rolled-back row count = %d, want 0", count)
	}
}

type column struct {
	name       string
	typ        string
	notNull    int
	defaultVal string
	pk         int
}

func tableColumns(t *testing.T, db *sql.DB, table string) []column {
	t.Helper()
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		t.Fatalf("PRAGMA table_info(%s) error = %v", table, err)
	}
	defer func() { _ = rows.Close() }()

	var cols []column
	for rows.Next() {
		var cid int
		var col column
		var dflt sql.NullString
		if err := rows.Scan(&cid, &col.name, &col.typ, &col.notNull, &dflt, &col.pk); err != nil {
			t.Fatalf("scan table_info(%s) error = %v", table, err)
		}
		if dflt.Valid {
			col.defaultVal = dflt.String
		}
		cols = append(cols, col)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("table_info(%s) rows error = %v", table, err)
	}
	return cols
}

func assertColumns(t *testing.T, table string, got, want []column) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s columns = %d, want %d: %+v", table, len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s column[%d] = %+v, want %+v", table, i, got[i], want[i])
		}
	}
}

func assertIndexColumn(t *testing.T, db *sql.DB, table, columnName string) {
	t.Helper()
	rows, err := db.Query("PRAGMA index_list(" + table + ")")
	if err != nil {
		t.Fatalf("PRAGMA index_list(%s) error = %v", table, err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var seq int
		var name, origin string
		var unique, partial int
		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			t.Fatalf("scan index_list(%s) error = %v", table, err)
		}
		var infoRows *sql.Rows
		infoRows, err = db.Query("PRAGMA index_info(" + name + ")")
		if err != nil {
			t.Fatalf("PRAGMA index_info(%s) error = %v", name, err)
		}
		for infoRows.Next() {
			var seqno, cid int
			var colName sql.NullString
			if err := infoRows.Scan(&seqno, &cid, &colName); err != nil {
				_ = infoRows.Close()
				t.Fatalf("scan index_info(%s) error = %v", name, err)
			}
			if colName.Valid && colName.String == columnName {
				_ = infoRows.Close()
				return
			}
		}
		if err := infoRows.Err(); err != nil {
			_ = infoRows.Close()
			t.Fatalf("index_info(%s) rows error = %v", name, err)
		}
		_ = infoRows.Close()
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("index_list(%s) rows error = %v", table, err)
	}
	t.Errorf("no index on %s(%s)", table, columnName)
}
