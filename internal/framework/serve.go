package framework

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

// Paths are the routes RegisterRoutes serves. The app adds these to its auth
// skip-list so the framework docs are reachable unauthenticated.
var Paths = []string{"/docs", "/api/v1/framework", "/manifest.schema.json", "/llms.txt"}

// RegisterRoutes mounts the generated framework docs on e: the human viewer at
// /docs plus the machine artifacts. Shared by the real API server and the
// no-database docs-preview command.
func RegisterRoutes(e *echo.Echo) {
	e.GET("/docs", func(c echo.Context) error {
		return c.HTMLBlob(http.StatusOK, docsHTML)
	})
	e.GET("/api/v1/framework", func(c echo.Context) error {
		return c.JSONBlob(http.StatusOK, frameworkJSON)
	})
	e.GET("/manifest.schema.json", func(c echo.Context) error {
		return c.JSONBlob(http.StatusOK, manifestSchemaJSON)
	})
	e.GET("/llms.txt", func(c echo.Context) error {
		return c.Blob(http.StatusOK, "text/plain; charset=utf-8", llmsTxt)
	})
}
