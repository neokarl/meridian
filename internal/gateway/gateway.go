// Package gateway is the platform's reverse-proxy edge: browser (and, later,
// peer) calls to a plugin's REST API flow through here so the platform injects
// the caller's identity server-side. BACKEND.md's "Platform Gateway" — the
// browser holds only the opaque session cookie; the gateway resolves the target
// from the service registry and sets the Bearer, so plugins verify a JWT that
// never touched the browser. This is the untrusted-edge (north-south) half of
// the mesh; service-to-service gRPC (east-west) stays direct-dial with per-hop
// interceptors.
package gateway

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/labstack/echo/v4"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	mw "github.com/neokarl/sdk-go/middleware"
	"platform/internal/registry"
)

// BearerInjector puts the caller's access token on an outgoing request. The BFF
// edge implements it by resolving the session cookie to its stored token.
//
// It is an interface so this package does not depend on how login works — a
// reverse proxy needs a bearer, not an OIDC implementation.
type BearerInjector interface {
	InjectSessionBearer(c echo.Context)
}

// Gateway proxies /<serviceId>/<path> to the target plugin's backend, injecting
// the session's access token.
type Gateway struct {
	bearer   BearerInjector
	registry *registry.Service
	proxy    *httputil.ReverseProxy
}

// New builds the gateway over a bearer injector (session→token) and the
// registry (serviceId→backend resolution).
func New(bearer BearerInjector, reg *registry.Service) *Gateway {
	g := &Gateway{bearer: bearer, registry: reg}
	g.proxy = &httputil.ReverseProxy{
		// The handler sets req.URL/Host per request (the target varies), so the
		// Director is a no-op. FlushInterval -1 streams SSE immediately.
		Director:       func(*http.Request) {},
		FlushInterval:  -1,
		ModifyResponse: stripUpstreamHeaders,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "upstream unavailable", http.StatusBadGateway)
		},
	}
	return g
}

// Register mounts the proxy route at the host root: `/<serviceId>/<path>`. Echo
// matches static routes (/healthz, /auth/*, /api/v1/*, /graphql, …) before this
// `:id` param, so host routes always win; the gateway is the root catch-all for
// everything else. Intentionally NOT a public path: the session-auth middleware
// runs first (populating identity), and the handler injects the bearer from the
// session cookie.
func (g *Gateway) Register(e *echo.Echo) {
	e.Any("/:id/*", g.handle)
}

func (g *Gateway) handle(c echo.Context) error {
	req := c.Request()

	// Resolve the target backend from the registry (tenant-scoped; only enabled
	// services with a backend). SSRF-safe: the URL always comes from a trusted,
	// installed manifest — never from the request.
	tenant := mw.TenantIDFrom(req.Context())
	base, ok := g.registry.BackendURL(req.Context(), tenant, c.Param("id"))
	if !ok || base == "" {
		return echo.NewHTTPError(http.StatusNotFound, "unknown service")
	}
	target, err := url.Parse(base)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadGateway, "bad service url")
	}

	// Authenticate server-side: replace any client Authorization with the
	// session's bearer. Best-effort — a token-less request still reaches the
	// plugin, which decides whether it requires auth.
	g.bearer.InjectSessionBearer(c)

	// Propagate correlation across the hop so logs/audit and the distributed
	// trace span both services as one request: reuse the host's request id (else
	// the upstream mw.RequestID mints a fresh one) and inject the active W3C trace
	// context (else the upstream otelecho starts a new root span). These are two
	// independent channels; httputil.ReverseProxy instruments neither.
	if rid := mw.RequestIDFrom(req.Context()); rid != "" {
		req.Header.Set(mw.HeaderRequestID, rid)
	}
	otel.GetTextMapPropagator().Inject(req.Context(), propagation.HeaderCarrier(req.Header))

	// Point the request at the plugin, dropping the /:id prefix.
	// The proxy clones the request, so mutating req here is safe.
	req.URL.Scheme = target.Scheme
	req.URL.Host = target.Host
	req.URL.Path = singleJoiningSlash(target.Path, "/"+c.Param("*"))
	req.Host = target.Host
	// req.URL.RawQuery is preserved as-is → query string passes through.

	g.proxy.ServeHTTP(c.Response(), req)
	return nil
}

// stripUpstreamHeaders removes headers the host already owns from the proxied
// response, so the client sees exactly one of each. The host's middleware set
// CORS, `X-Request-Id`, and `Vary` before the handler ran; the reverse proxy then
// copies the upstream plugin's copies on top. Duplicate `Access-Control-Allow-Origin`
// values are rejected by browsers ("failed to fetch"); a duplicate request id
// breaks log correlation. The gateway owns all of these now that calls reach the
// plugin server-to-server.
func stripUpstreamHeaders(resp *http.Response) error {
	for _, h := range []string{
		"Access-Control-Allow-Origin",
		"Access-Control-Allow-Credentials",
		"Access-Control-Allow-Methods",
		"Access-Control-Allow-Headers",
		"Access-Control-Expose-Headers",
		"Access-Control-Max-Age",
		"X-Request-Id",
		"Vary",
	} {
		resp.Header.Del(h)
	}
	return nil
}

func singleJoiningSlash(a, b string) string {
	aslash := strings.HasSuffix(a, "/")
	bslash := strings.HasPrefix(b, "/")
	switch {
	case aslash && bslash:
		return a + b[1:]
	case !aslash && !bslash:
		return a + "/" + b
	}
	return a + b
}
