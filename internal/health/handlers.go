// Package health exposes liveness + readiness endpoints. Per BACKEND.md
// every service ships health checks.
package health

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
)

// Pinger is any dependency whose reachability gates readiness (the event bus).
type Pinger interface {
	HealthCheck(ctx context.Context) error
}

type Handlers struct {
	startedAt time.Time
	version   string
	pubsub    Pinger
}

func New(version string, ps Pinger) *Handlers {
	return &Handlers{startedAt: time.Now(), version: version, pubsub: ps}
}

func (h *Handlers) Register(e *echo.Echo) {
	e.GET("/healthz", h.live)
	e.GET("/readyz", h.ready)
}

// /healthz — process is up. Always 200 once the server is accepting requests.
func (h *Handlers) live(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{
		"status":  "ok",
		"version": h.version,
		"uptime":  time.Since(h.startedAt).String(),
	})
}

// /readyz — dependencies are reachable. 503 if any check fails.
func (h *Handlers) ready(c echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
	defer cancel()

	checks := map[string]string{"pubsub": "ok"}
	overall := http.StatusOK
	if err := h.pubsub.HealthCheck(ctx); err != nil {
		checks["pubsub"] = err.Error()
		overall = http.StatusServiceUnavailable
	}
	return c.JSON(overall, map[string]any{
		"status": map[bool]string{true: "ok", false: "degraded"}[overall == http.StatusOK],
		"checks": checks,
	})
}
