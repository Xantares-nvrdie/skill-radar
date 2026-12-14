package database

import (
	"context"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/api/migrations"
)

// RequiredSchemaVersion returns the highest migration version embedded in the binary.
func RequiredSchemaVersion() (int64, error) {
	return maxMigrationVersion(migrations.FS)
}

func maxMigrationVersion(fsys fs.FS) (int64, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return 0, fmt.Errorf("read embedded migrations: %w", err)
	}

	var maxVer int64
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		prefix, _, ok := strings.Cut(entry.Name(), "_")
		if !ok {
			continue
		}
		v, err := strconv.ParseInt(prefix, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("parse migration version from %q: %w", entry.Name(), err)
		}
		if v > maxVer {
			maxVer = v
		}
	}
	if maxVer == 0 {
		return 0, fmt.Errorf("no sql migrations found")
	}
	return maxVer, nil
}

// CheckSchemaVersion verifies that goose_db_version is at least as new as the embedded migrations.
func CheckSchemaVersion(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	required, err := RequiredSchemaVersion()
	if err != nil {
		return 0, err
	}

	var current int64
	err = pool.QueryRow(
		ctx,
		`SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied = TRUE`,
	).Scan(&current)
	if err != nil {
		return 0, fmt.Errorf("query goose_db_version: %w", err)
	}

	if current < required {
		return current, fmt.Errorf("database schema version %d is behind required version %d", current, required)
	}
	return current, nil
}
