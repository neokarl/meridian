package audit

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"github.com/neokarl/sdk-go/contracts"
)

type Handlers struct{ log Logger }

func NewHandlers(log Logger) *Handlers { return &Handlers{log: log} }

func (h *Handlers) Register(g *echo.Group) {
	g.GET("/audit", h.list)
}

// GET /api/v1/audit?limit=N — recent entries, newest last.
//
// Phase 1: open to any caller for the dev demo. Production must gate on a
// `platform.audit.read` permission (see TODO #3).
func (h *Handlers) list(c echo.Context) error {
	limit := 100
	if q := c.QueryParam("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			limit = n
		}
	}
	entries := h.log.List(c.Request().Context(), limit)
	return c.JSON(http.StatusOK, contracts.Ok(entries))
}
