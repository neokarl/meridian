package registry

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/neokarl/sdk-go/contracts"
	platerr "github.com/neokarl/sdk-go/errors"
	mw "github.com/neokarl/sdk-go/middleware"

	"platform/internal/authz"
)

// Handlers binds the registry service to Echo. Per BACKEND.md handlers are
// thin: parse + validate + delegate + envelope. No business logic.
type Handlers struct{ svc *Service }

func NewHandlers(svc *Service) *Handlers { return &Handlers{svc: svc} }

func (h *Handlers) Register(g *echo.Group) {
	g.GET("/services", h.list)
	g.GET("/services/manifests", h.manifests)
	g.POST("/services", h.install)
	g.GET("/services/:id", h.get)
	g.PATCH("/services/:id", h.update)
	g.POST("/services/:id/refresh", h.refresh)
	g.DELETE("/services/:id", h.uninstall)
}

// GET /api/v1/services — full ServiceRecord list (lifecycle + manifest).
func (h *Handlers) list(c echo.Context) error {
	tenant := mw.TenantIDFrom(c.Request().Context())
	records, err := h.svc.List(c.Request().Context(), tenant)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, contracts.Ok(records))
}

// GET /api/v1/services/manifests — enabled-only manifest list consumed by
// the shell's federation loader (platform/frontend).
func (h *Handlers) manifests(c echo.Context) error {
	tenant := mw.TenantIDFrom(c.Request().Context())
	registry, err := h.svc.ListEnabled(c.Request().Context(), tenant)
	if err != nil {
		return err
	}
	// Returned raw (not enveloped) for direct consumption by the federation
	// loader. Other endpoints use the envelope.
	return c.JSON(http.StatusOK, registry)
}

func (h *Handlers) get(c echo.Context) error {
	tenant := mw.TenantIDFrom(c.Request().Context())
	rec, err := h.svc.Get(c.Request().Context(), tenant, c.Param("id"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, contracts.Ok(rec))
}

func (h *Handlers) install(c echo.Context) error {
	if err := authz.CheckAdmin(c); err != nil {
		return err
	}
	var manifest contracts.ServiceManifest
	if err := c.Bind(&manifest); err != nil {
		return platerr.Wrap(err, platerr.CodeBadRequest, "invalid manifest payload")
	}
	tenant := mw.TenantIDFrom(c.Request().Context())
	rec, err := h.svc.Install(c.Request().Context(), tenant, manifest)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, contracts.Ok(rec))
}

type updateBody struct {
	Enabled *bool `json:"enabled,omitempty"`
}

func (h *Handlers) update(c echo.Context) error {
	if err := authz.CheckAdmin(c); err != nil {
		return err
	}
	var body updateBody
	if err := c.Bind(&body); err != nil {
		return platerr.Wrap(err, platerr.CodeBadRequest, "invalid request body")
	}
	tenant := mw.TenantIDFrom(c.Request().Context())
	id := c.Param("id")
	if body.Enabled != nil {
		rec, err := h.svc.SetEnabled(c.Request().Context(), tenant, id, *body.Enabled)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, contracts.Ok(rec))
	}
	return platerr.New(platerr.CodeBadRequest, "no updatable fields in body")
}

// POST /api/v1/services/:id/refresh — re-fetch the service's live manifest from
// its own backend and re-apply it, so newly-added APIs/routes load without a
// re-install. Admin-only.
func (h *Handlers) refresh(c echo.Context) error {
	if err := authz.CheckAdmin(c); err != nil {
		return err
	}
	tenant := mw.TenantIDFrom(c.Request().Context())
	res, err := h.svc.Refresh(c.Request().Context(), tenant, c.Param("id"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, contracts.Ok(res))
}

func (h *Handlers) uninstall(c echo.Context) error {
	if err := authz.CheckAdmin(c); err != nil {
		return err
	}
	tenant := mw.TenantIDFrom(c.Request().Context())
	if err := h.svc.Uninstall(c.Request().Context(), tenant, c.Param("id")); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
