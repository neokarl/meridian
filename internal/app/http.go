// http.go — builds the Echo instance: the middleware chain plus every HTTP
// handler the platform serves. The only place in the composition root that
// touches Echo directly.
package app

import (
	"log/slog"

	"github.com/labstack/echo/v4"
	"go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho"

	sdkauth "github.com/neokarl/sdk-go/auth"
	mw "github.com/neokarl/sdk-go/middleware"
	"platform/internal/audit"
	"platform/internal/auth"
	"platform/internal/framework"
	"platform/internal/gateway"
	"platform/internal/graphql"
	"platform/internal/health"
	"platform/internal/navigation"
	"platform/internal/permissions"
	"platform/internal/registry"
)

// publicPaths bypass the session-auth middleware: health probes, the generated
// framework docs, the GraphQL subgraph (the router calls it; it verifies its own
// JWT), and the BFF edge (which owns login + its own session cookie).
var publicPaths = append([]string{
	"/healthz", "/readyz", "/graphql",
	"/auth/login", "/auth/callback", "/auth/logout", "/api/graphql",
}, framework.Paths...)

// HTTPHandler assembles the REST surface: middleware chain, health endpoints,
// the framework docs, and the per-service handler groups under /api/v1.
func (c *Container) HTTPHandler(log *slog.Logger) *echo.Echo {
	e := echo.New()
	e.HideBanner = true
	e.HTTPErrorHandler = mw.ErrorHandler()

	// Middleware order matters: id → tenant → logger (uses both) → recover
	// → CORS → auth (verifier-driven, bypasses the public paths above).
	e.Use(
		otelecho.Middleware("platform"), // outermost: one server span per request
		mw.RequestID(),
		mw.Tenant(c.cfg.DefaultTenant),
		mw.Logger(log),
		mw.Recover(),
		mw.CORS(c.cfg.CORSOrigins),
		auth.Middleware(auth.Config{
			Verifier:  c.verifier,
			SkipPaths: publicPaths,
		}),
	)

	health.New(c.cfg.Version, c.events).Register(e)
	framework.RegisterRoutes(e) // /docs + machine artifacts (the generated contract)

	// GraphQL subgraph (Apollo Federation). The router composes this with peer
	// subgraphs; it also resolves User entities referenced by other services.
	// When OIDC is on, verify the forwarded bearer (Optional: introspection /
	// composition without a token still works) so `me` and RBAC see identity.
	gql := echo.WrapHandler(graphql.Handler(c.users))
	if c.authVerifier != nil {
		e.Any("/graphql", gql, c.authVerifier.EchoMiddleware(sdkauth.MiddlewareConfig{Optional: true}))
	} else {
		e.Any("/graphql", gql)
	}

	// BFF edge (OIDC login + GraphQL proxy), when configured.
	if c.bff != nil {
		c.bff.Register(e)
		// Service gateway: browser→plugin REST/SSE flows through here so the
		// platform injects the session's bearer server-side (the browser never
		// holds a JWT). Needs the BFF (token) + the registry (target resolution).
		gateway.New(c.bff, c.registry).Register(e)
	}

	v1 := e.Group("/api/v1")
	auth.NewMeHandlers(c.users).Register(v1)
	registry.NewHandlers(c.registry).Register(v1)
	navigation.NewHandlers(c.nav).Register(v1)
	audit.NewHandlers(c.audit).Register(v1)
	// Admin authz surface (PAP + user/role management), when Keycloak is wired.
	if c.authzAdmin != nil {
		permissions.NewHandlers(c.authzAdmin).Register(v1)
	}

	return e
}
