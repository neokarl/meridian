// handlers.go — GET /auth/me. Login and logout now live in the BFF edge
// (bff.go): the browser signs in through Keycloak's Authorization-Code
// flow and holds only an opaque session cookie. This handler reports who the
// current session belongs to; the auth middleware has already resolved the
// cookie into an identity on the context.

package auth

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/neokarl/sdk-go/contracts"
	platerr "github.com/neokarl/sdk-go/errors"
	mw "github.com/neokarl/sdk-go/middleware"
	"platform/internal/users"
)

type MeHandlers struct {
	users *users.Service
}

func NewMeHandlers(u *users.Service) *MeHandlers {
	return &MeHandlers{users: u}
}

func (h *MeHandlers) Register(g *echo.Group) {
	g.GET("/auth/me", h.me)
}

type publicUser struct {
	ID          string   `json:"id"`
	Username    string   `json:"username"`
	DisplayName string   `json:"displayName"`
	Email       string   `json:"email,omitempty"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	TenantID    string   `json:"tenantId"`
}

func toPublic(u *users.User) publicUser {
	return publicUser{
		ID:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Email:       u.Email,
		Roles:       u.Roles,
		Permissions: u.Permissions,
		TenantID:    u.TenantID,
	}
}

func (h *MeHandlers) me(c echo.Context) error {
	userID := mw.UserIDFrom(c.Request().Context())
	if userID == "" {
		return platerr.New(platerr.CodeUnauthorized, "not signed in")
	}
	u, err := h.users.GetByID(c.Request().Context(), userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, contracts.Ok(toPublic(u)))
}
