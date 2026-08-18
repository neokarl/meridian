// middleware.go — the Echo middleware that verifies the inbound credential,
// resolves the Identity, and binds it onto the request context for downstream
// handlers to consume.

package auth

import (
	"strings"

	"github.com/labstack/echo/v4"

	platerr "github.com/neokarl/sdk-go/errors"
	mw "github.com/neokarl/sdk-go/middleware"
)

// Middleware returns an Echo middleware that:
//   - extracts the bearer token (or X-Dev-User in dev)
//   - calls verifier.Verify
//   - on success, binds user id / permissions / tenant onto the context
//   - on failure of a *protected* route, returns 401
//
// Routes the caller marks via SkipPaths (e.g. /healthz) bypass verification.
type Config struct {
	Verifier  Verifier
	SkipPaths []string
}

func Middleware(cfg Config) echo.MiddlewareFunc {
	skips := map[string]struct{}{}
	for _, p := range cfg.SkipPaths {
		skips[p] = struct{}{}
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if _, skip := skips[c.Path()]; skip {
				return next(c)
			}
			token := bearer(c)
			if token == "" {
				// No identity. Allow the request to proceed unauthenticated;
				// individual handlers / RBAC middleware enforce when needed.
				return next(c)
			}
			id, err := cfg.Verifier.Verify(c.Request().Context(), token)
			if err != nil {
				return platerr.Wrap(err, platerr.CodeUnauthorized, "invalid identity")
			}
			ctx := mw.WithUserID(c.Request().Context(), id.UserID)
			ctx = mw.WithUserPermissions(ctx, id.Permissions)
			if id.TenantID != "" {
				ctx = mw.WithTenantID(ctx, id.TenantID)
			}
			c.SetRequest(c.Request().WithContext(ctx))
			return next(c)
		}
	}
}

func bearer(c echo.Context) string {
	if h := c.Request().Header.Get(echo.HeaderAuthorization); h != "" {
		if strings.HasPrefix(h, "Bearer ") {
			return strings.TrimPrefix(h, "Bearer ")
		}
	}
	// The BFF login sets the opaque platform session as an httpOnly cookie; the
	// browser edge authenticates off it (SessionVerifier resolves session →
	// user). Cookie name mirrors bff.sessionCookie.
	if ck, err := c.Cookie("platform_session"); err == nil && ck.Value != "" {
		return ck.Value
	}
	// Dev fallback (only the DevVerifier accepts this format).
	if dev := c.Request().Header.Get("X-Dev-User"); dev != "" {
		return dev
	}
	return ""
}
