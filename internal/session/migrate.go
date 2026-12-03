package session

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// schemaVersion is the latest PRAGMA user_version this binary can write.
// Legacy files (version 0, including pre-versioned DBs) run every step.
const schemaVersion = 2

type migration struct {
	version int
	apply   func(context.Context, *sql.DB) error
}

type columnDDL struct {
	name string
	ddl  string
}

var sessionMigrations = []migration{
	{1, applySessionsV1},
	{2, applySubtasksV2},
}

func migrateSQLite(ctx context.Context, db *sql.DB) error {
	return applyMigrations(ctx, db, sessionMigrations, schemaVersion)
}

func applyMigrations(ctx context.Context, db *sql.DB, steps []migration, current int) error {
	ver, err := userVersion(ctx, db)
	if err != nil {
		return err
	}
	if ver > current {
		return fmt.Errorf("sqlite: schema version %d is newer than supported %d", ver, current)
	}
	for _, step := range steps {
		if step.version <= ver {
			continue
		}
		if err := step.apply(ctx, db); err != nil {
			return fmt.Errorf("sqlite: migrate to v%d: %w", step.version, err)
		}
		if err := setUserVersion(ctx, db, step.version); err != nil {
			return err
		}
		ver = step.version
	}
	return nil
}

func applySessionsV1(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("apply sessions schema: %w", err)
	}
	return addMissingColumns(ctx, db, "sessions", []columnDDL{
		{"turns_json", `ALTER TABLE sessions ADD COLUMN turns_json TEXT NOT NULL DEFAULT '[]'`},
		{"cache_read_tokens", `ALTER TABLE sessions ADD COLUMN cache_read_tokens INTEGER NOT NULL DEFAULT 0`},
		{"cache_write_tokens", `ALTER TABLE sessions ADD COLUMN cache_write_tokens INTEGER NOT NULL DEFAULT 0`},
	})
}

func applySubtasksV2(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, subtaskSchema); err != nil {
		return fmt.Errorf("apply subtask schema: %w", err)
	}
	return addMissingColumns(ctx, db, "subtasks", []columnDDL{
		{"parent_job_id", `ALTER TABLE subtasks ADD COLUMN parent_job_id TEXT NOT NULL DEFAULT ''`},
		{"depth", `ALTER TABLE subtasks ADD COLUMN depth INTEGER NOT NULL DEFAULT 0`},
		{"history", `ALTER TABLE subtasks ADD COLUMN history TEXT NOT NULL DEFAULT '[]'`},
	})
}

func addMissingColumns(ctx context.Context, db *sql.DB, table string, cols []columnDDL) error {
	for _, col := range cols {
		ok, err := hasColumn(ctx, db, table, col.name)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		if _, err := db.ExecContext(ctx, col.ddl); err != nil {
			return fmt.Errorf("add column %s.%s: %w", table, col.name, err)
		}
	}
	return nil
}

func hasColumn(ctx context.Context, db *sql.DB, table, name string) (bool, error) {
	switch table {
	case "sessions", "subtasks":
	default:
		return false, fmt.Errorf("sqlite: unknown table %q", table)
	}
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+table+")")
	if err != nil {
		return false, fmt.Errorf("sqlite: pragma table_info: %w", err)
	}
	defer func() { _ = rows.Close() }() // rows; close error is not actionable
	for rows.Next() {
		var cid, notnull, pk int
		var colName, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &colName, &colType, &notnull, &dflt, &pk); err != nil {
			return false, fmt.Errorf("sqlite: scan table_info: %w", err)
		}
		if strings.EqualFold(colName, name) {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("sqlite: table_info rows: %w", err)
	}
	return false, nil
}

func userVersion(ctx context.Context, db *sql.DB) (int, error) {
	var v int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		return 0, fmt.Errorf("sqlite: pragma user_version: %w", err)
	}
	return v, nil
}

func setUserVersion(ctx context.Context, db *sql.DB, v int) error {
	// PRAGMA user_version does not accept bound parameters.
	_, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", v))
	if err != nil {
		return fmt.Errorf("sqlite: set user_version %d: %w", v, err)
	}
	return nil
}
