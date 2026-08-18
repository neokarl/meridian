package gateway

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

// TestRootParamPrecedence confirms echo matches the platform's static host routes
// before the gateway's root `/:id/*` catch-all — so mounting the gateway at the
// root doesn't shadow /healthz, /auth/*, /api/v1/*, /graphql — and that
// registering them together doesn't panic. The gateway catches everything else.
func TestRootParamPrecedence(t *testing.T) {
	e := echo.New()
	e.GET("/healthz", func(c echo.Context) error { return c.String(200, "health") })
	e.GET("/readyz", func(c echo.Context) error { return c.String(200, "ready") })
	e.Any("/graphql", func(c echo.Context) error { return c.String(200, "graphql") })
	e.Any("/api/graphql", func(c echo.Context) error { return c.String(200, "bff-graphql") })
	e.GET("/auth/login", func(c echo.Context) error { return c.String(200, "login") })
	v1 := e.Group("/api/v1")
	v1.GET("/services/manifests", func(c echo.Context) error { return c.String(200, "manifests") })
	v1.GET("/auth/me", func(c echo.Context) error { return c.String(200, "me") })

	// The gateway catch-all — registered last, exactly as Register does.
	e.Any("/:id/*", func(c echo.Context) error {
		return c.String(200, "gw:"+c.Param("id")+":"+c.Param("*"))
	})

	cases := []struct{ path, want string }{
		{"/healthz", "health"},
		{"/readyz", "ready"},
		{"/graphql", "graphql"},
		{"/api/graphql", "bff-graphql"},
		{"/auth/login", "login"},
		{"/api/v1/services/manifests", "manifests"},
		{"/api/v1/auth/me", "me"},
		{"/agents/api/v1/agents", "gw:agents:api/v1/agents"},
		{"/agents/api/v1/conversations/abc-123/stream", "gw:agents:api/v1/conversations/abc-123/stream"},
		{"/engagements/api/v1/engagements", "gw:engagements:api/v1/engagements"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if got := rec.Body.String(); got != tc.want {
			t.Errorf("%s -> %q (code %d), want %q", tc.path, got, rec.Code, tc.want)
		}
	}
}
