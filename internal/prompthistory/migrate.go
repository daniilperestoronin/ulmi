package prompthistory

import (
	"context"
	"database/sql"
	"fmt"
)

// schemaVersion is the latest PRAGMA user_version this binary can write.
const schemaVersion = 1

type migration struct {
	version int
	apply   func(context.Context, *sql.DB) error
}

var historyMigrations = []migration{
	{1, applyPromptHistoryV1},
}

func migrateSQLite(ctx context.Context, db *sql.DB) error {
	return applyMigrations(ctx, db, historyMigrations, schemaVersion)
}

func applyMigrations(ctx context.Context, db *sql.DB, steps []migration, current int) error {
	ver, err := userVersion(ctx, db)
	if err != nil {
		return err
	}
	if ver > current {
		return fmt.Errorf("prompt history sqlite: schema version %d is newer than supported %d", ver, current)
	}
	for _, step := range steps {
		if step.version <= ver {
			continue
		}
		if err := step.apply(ctx, db); err != nil {
			return fmt.Errorf("prompt history sqlite: migrate to v%d: %w", step.version, err)
		}
		if err := setUserVersion(ctx, db, step.version); err != nil {
			return err
		}
		ver = step.version
	}
	return nil
}

func applyPromptHistoryV1(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}

func userVersion(ctx context.Context, db *sql.DB) (int, error) {
	var v int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		return 0, fmt.Errorf("prompt history sqlite: pragma user_version: %w", err)
	}
	return v, nil
}

func setUserVersion(ctx context.Context, db *sql.DB, v int) error {
	_, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", v))
	if err != nil {
		return fmt.Errorf("prompt history sqlite: set user_version %d: %w", v, err)
	}
	return nil
}
