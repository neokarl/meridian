package navigation

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/neokarl/sdk-go/contracts"
	mw "github.com/neokarl/sdk-go/middleware"
)

type Handlers struct{ svc *Service }

func NewHandlers(svc *Service) *Handlers { return &Handlers{svc: svc} }

func (h *Handlers) Register(g *echo.Group) {
	g.GET("/navigation", h.tree)
}

func (h *Handlers) tree(c echo.Context) error {
	tenant := mw.TenantIDFrom(c.Request().Context())
	items, err := h.svc.Tree(c.Request().Context(), tenant)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, contracts.Ok(items))
}
