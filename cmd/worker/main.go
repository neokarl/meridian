// Command worker runs background jobs via Asynq. Phase 1 ships zero
// handlers — boot logs a notice and exits. See app/jobs for the TODOs.
package main

import (
	"log/slog"

	"github.com/neokarl/sdk-go/observability"
	"platform/internal/config"
)

func main() {
	cfg := config.Load()
	log := observability.NewLogger("platform-worker", cfg.Version, cfg.Env)
	log.Info("worker booted with zero handlers; Phase 1 ships no jobs yet")
	// TODO: wire Asynq server, register handlers from app/jobs.
	_ = slog.LevelDebug
}
