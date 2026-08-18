// Command scheduler enqueues recurring jobs via Asynq's periodic task
// manager. Phase 1 ships no recurring jobs.
package main

import (
	"github.com/neokarl/sdk-go/observability"
	"platform/internal/config"
)

func main() {
	cfg := config.Load()
	log := observability.NewLogger("platform-scheduler", cfg.Version, cfg.Env)
	log.Info("scheduler booted with no periodic tasks; Phase 1 ships none yet")
	// TODO: register periodic tasks (e.g. service manifest re-validation,
	// audit log archival, session cleanup).
}
