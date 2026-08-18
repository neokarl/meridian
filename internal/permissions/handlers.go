package permissions

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/neokarl/sdk-go/contracts"
	platerr "github.com/neokarl/sdk-go/errors"

	"platform/internal/authz"
	"platform/internal/keycloak"
)

// Handlers is the admin API (PAP + user/role management) over the Keycloak Admin
// client. All routes require the platform.admin entitlement — this is a PEP.
type Handlers struct{ admin *keycloak.Admin }

func NewHandlers(admin *keycloak.Admin) *Handlers { return &Handlers{admin: admin} }

func (h *Handlers) Register(g *echo.Group) {
	a := g.Group("/admin", authz.RequireAdmin)
	a.GET("/roles", h.listRoles)
	a.POST("/roles", h.createRole)
	a.GET("/roles/:name", h.getRole)
	a.DELETE("/roles/:name", h.deleteRole)
	a.PUT("/roles/:name/grants", h.setGrants)
	a.PUT("/roles/:name/composites", h.setComposites)
	a.GET("/scopes", h.listScopes)
	a.GET("/users", h.listUsers)
	a.GET("/users/:id/roles", h.userRoles)
	a.POST("/users/:id/roles", h.assignRoles)
	a.DELETE("/users/:id/roles", h.unassignRoles)
}

func (h *Handlers) listRoles(c echo.Context) error {
	roles, err := h.admin.ListRoles(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, contracts.Ok(roles))
}

type roleBody struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h *Handlers) createRole(c echo.Context) error {
	var b roleBody
	if err := c.Bind(&b); err != nil || b.Name == "" {
		return platerr.New(platerr.CodeBadRequest, "role name is required")
	}
	if err := h.admin.EnsureRole(c.Request().Context(), b.Name, b.Description); err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, contracts.Ok(map[string]string{"name": b.Name}))
}

type roleDetail struct {
	Name       string   `json:"name"`
	Grants     []string `json:"grants"`
	Composites []string `json:"composites"`
}

func (h *Handlers) getRole(c echo.Context) error {
	ctx := c.Request().Context()
	name := c.Param("name")
	grants, err := h.admin.RoleGrants(ctx, name)
	if err != nil {
		return err
	}
	comps, err := h.admin.RoleComposites(ctx, name)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(comps))
	for _, r := range comps {
		names = append(names, r.Name)
	}
	return c.JSON(http.StatusOK, contracts.Ok(roleDetail{Name: name, Grants: grants, Composites: names}))
}

func (h *Handlers) deleteRole(c echo.Context) error {
	if err := h.admin.DeleteRole(c.Request().Context(), c.Param("name")); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

type scopesBody struct {
	Scopes []string `json:"scopes"`
}

func (h *Handlers) setGrants(c echo.Context) error {
	var b scopesBody
	if err := c.Bind(&b); err != nil {
		return platerr.Wrap(err, platerr.CodeBadRequest, "invalid body")
	}
	if err := h.admin.SetRoleGrants(c.Request().Context(), c.Param("name"), b.Scopes); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

type rolesBody struct {
	Roles []string `json:"roles"`
}

func (h *Handlers) setComposites(c echo.Context) error {
	var b rolesBody
	if err := c.Bind(&b); err != nil {
		return platerr.Wrap(err, platerr.CodeBadRequest, "invalid body")
	}
	if err := h.admin.SetRoleComposites(c.Request().Context(), c.Param("name"), b.Roles); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *Handlers) listScopes(c echo.Context) error {
	scopes, err := h.admin.ListScopes(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, contracts.Ok(scopes))
}

func (h *Handlers) listUsers(c echo.Context) error {
	users, err := h.admin.ListUsers(c.Request().Context(), c.QueryParam("search"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, contracts.Ok(users))
}

func (h *Handlers) userRoles(c echo.Context) error {
	roles, err := h.admin.UserRoles(c.Request().Context(), c.Param("id"))
	if err != nil {
		return err
	}
	names := make([]string, 0, len(roles))
	for _, r := range roles {
		names = append(names, r.Name)
	}
	return c.JSON(http.StatusOK, contracts.Ok(names))
}

func (h *Handlers) assignRoles(c echo.Context) error {
	var b rolesBody
	if err := c.Bind(&b); err != nil {
		return platerr.Wrap(err, platerr.CodeBadRequest, "invalid body")
	}
	if err := h.admin.AssignRoles(c.Request().Context(), c.Param("id"), b.Roles); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *Handlers) unassignRoles(c echo.Context) error {
	var b rolesBody
	if err := c.Bind(&b); err != nil {
		return platerr.Wrap(err, platerr.CodeBadRequest, "invalid body")
	}
	if err := h.admin.UnassignRoles(c.Request().Context(), c.Param("id"), b.Roles); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
