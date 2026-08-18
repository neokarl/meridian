// Command migrate applies the platform's embedded SQL migrations to the
// Postgres database identified by POSTGRES_DSN (or the standard config env).
// It is the only thing that creates/alters schema — cmd/api no longer
// migrates on boot. Run it before starting the API, e.g. in a deploy step:
//
//	POSTGRES_DSN=postgres://... go run ./cmd/migrate
//
// Apply is idempotent: each migration runs once, tracked in schema_migrations.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"platform/internal/config"
	"platform/migrations"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)

	cfg := config.Load()
	if cfg.PostgresDSN == "" {
		log.Error("migrate: POSTGRES_DSN is required")
		os.Exit(1)
	}

	db, err := gorm.Open(postgres.Open(cfg.PostgresDSN), &gorm.Config{})
	if err != nil {
		log.Error("migrate: open postgres", "err", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if err := migrations.Apply(ctx, db, log); err != nil {
		log.Error("migrate: apply failed", "err", err)
		os.Exit(1)
	}

	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
}
