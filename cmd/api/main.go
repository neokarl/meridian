// Command api boots the platform HTTP + gRPC server.
//
// main.go is the boot sequence and nothing more — all wiring lives in the
// composition root (internal/app): app.Build constructs the services, and the
// Container exposes the transport surfaces (HTTPHandler, StartGRPC) and
// lifecycle (Seed, Close). server.go owns the graceful HTTP lifecycle.
//
// Routes and gRPC services are registered by internal/app; see that package.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/neokarl/sdk-go/observability"
	"platform/internal/app"
	"platform/internal/config"
)

func main() {
	cfg := config.Load()
	log := observability.NewLogger("platform-api", cfg.Version, cfg.Env)
	slog.SetDefault(log)

	// Tracing: instruments the SDK's HTTP + gRPC surfaces. Non-fatal if it can't
	// start. Exporter is stdout unless OTEL_EXPORTER_OTLP_ENDPOINT is set.
	//
	// This binary owns its process, so it installs the provider globally — that
	// is what lets libraries we don't wire by hand emit spans into the same
	// trace.
	tracing, err := observability.NewTracing(context.Background(), observability.WithGlobal(
		observability.TracingConfig{
			ServiceName:    "platform",
			ServiceVersion: cfg.Version,
			Endpoint:       os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
			Protocol:       os.Getenv("OTEL_EXPORTER_OTLP_PROTOCOL"),
		}))
	if err != nil {
		log.Warn("telemetry.init", "err", err)
	} else {
		defer func() { _ = tracing.Close(context.Background()) }()
	}

	c, err := app.Build(cfg, log)
	if err != nil {
		c.Close()
		fatal(log, "app.build", err)
	}
	defer c.Close()

	c.Seed(log)

	grpcStop, err := c.StartGRPC(log)
	if err != nil {
		fatal(log, "grpc.start", err)
	}
	defer grpcStop()

	consumersStop := c.StartConsumers(log)
	defer consumersStop()

	runServer(c.HTTPHandler(log), cfg, log)
}

// fatal logs a boot-time failure and exits non-zero. Anything that fails during
// composition is fatal, so fatal owns the exit.
func fatal(log *slog.Logger, op string, err error) {
	log.LogAttrs(context.Background(), slog.LevelError, op,
		slog.String("error", err.Error()))
	os.Exit(1)
}
