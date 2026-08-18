// server.go — graceful HTTP server lifecycle: start, wait for signal,
// shut down with a bounded timeout. No business logic.

package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"

	"platform/internal/config"
)

const shutdownTimeout = 10 * time.Second

func runServer(e *echo.Echo, cfg config.Config, log *slog.Logger) {
	srv := &http.Server{
		Addr:              cfg.BindAddr,
		Handler:           e,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.LogAttrs(ctx, slog.LevelInfo, "server.listen",
			slog.String("addr", cfg.BindAddr),
			slog.String("version", cfg.Version))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.LogAttrs(ctx, slog.LevelError, "server.error",
				slog.String("error", err.Error()))
			stop()
		}
	}()

	<-ctx.Done()
	log.LogAttrs(context.Background(), slog.LevelInfo, "server.shutdown")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.LogAttrs(shutdownCtx, slog.LevelError, "server.shutdown.error",
			slog.String("error", err.Error()))
	}
}
