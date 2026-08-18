// Package authz holds the platform's own policy-enforcement helpers — the
// checks the *host* applies to its own admin surfaces, as distinct from
// internal/permissions, which models the authorization a plugin declares.
//
// It exists because the same rule was written twice, differently: one an echo
// middleware, one an inline guard returning an error, both named requireAdmin,
// both meaning "holder of platform.admin". Two spellings of a security check is
// one more than is safe.
package authz

import (
	"github.com/labstack/echo/v4"

	platerr "github.com/neokarl/sdk-go/errors"
	mw "github.com/neokarl/sdk-go/middleware"
)

// AdminScope is the entitlement that permits administering the platform itself:
// the authorization model, the service registry, users and roles.
const AdminScope = "platform.admin"

// RequireAdmin is echo middleware refusing any caller without [AdminScope].
// Use it on a whole group of admin routes.
func RequireAdmin(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if err := CheckAdmin(c); err != nil {
			return err
		}
		return next(c)
	}
}

// CheckAdmin returns an error unless the caller holds [AdminScope]. Use it
// inside a handler when only some of a group's routes are admin-only — the
// registry's reads are public and its mutations are not.
func CheckAdmin(c echo.Context) error {
	for _, p := range mw.UserPermissionsFrom(c.Request().Context()) {
		if p == AdminScope {
			return nil
		}
	}
	return platerr.New(platerr.CodeForbidden, AdminScope+" permission required")
}
