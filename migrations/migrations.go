// Package migrations embeds the platform's SQL schema files and applies them
// in order. The .sql files in this directory are the single source of truth
// for the Postgres schema; cmd/migrate drives Apply. Each file runs once and
// is recorded in the schema_migrations table, so Apply is idempotent — safe
// to run on every deploy.
package migrations

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strings"

	"embed"

	"gorm.io/gorm"
)

//go:embed *.sql
var files embed.FS

// Apply runs every embedded *.sql migration (lexically ordered by filename)
// that has not yet been recorded in schema_migrations. Each file is applied
// inside a transaction together with its bookkeeping insert, so a failure
// leaves no partial version recorded. Already-applied files are skipped.
func Apply(ctx context.Context, db *gorm.DB, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}

	if err := db.WithContext(ctx).Exec(
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`).Error; err != nil {
		return fmt.Errorf("migrations: ensure schema_migrations: %w", err)
	}

	names, err := sqlFiles()
	if err != nil {
		return err
	}

	applied := 0
	for _, name := range names {
		var count int64
		if err := db.WithContext(ctx).
			Raw(`SELECT count(1) FROM schema_migrations WHERE version = ?`, name).
			Scan(&count).Error; err != nil {
			return fmt.Errorf("migrations: check %s: %w", name, err)
		}
		if count > 0 {
			log.LogAttrs(ctx, slog.LevelDebug, "migration.skip", slog.String("version", name))
			continue
		}

		body, err := files.ReadFile(name)
		if err != nil {
			return fmt.Errorf("migrations: read %s: %w", name, err)
		}

		if err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec(string(body)).Error; err != nil {
				return err
			}
			return tx.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, name).Error
		}); err != nil {
			return fmt.Errorf("migrations: apply %s: %w", name, err)
		}

		log.LogAttrs(ctx, slog.LevelInfo, "migration.applied", slog.String("version", name))
		applied++
	}

	log.LogAttrs(ctx, slog.LevelInfo, "migrations.done",
		slog.Int("applied", applied), slog.Int("total", len(names)))
	return nil
}

// sqlFiles returns the embedded migration filenames sorted lexically.
func sqlFiles() ([]string, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, fmt.Errorf("migrations: read dir: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}
