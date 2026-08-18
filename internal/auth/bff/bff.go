// Package bff is the platform's backend-for-frontend login edge.
//
// It runs the OIDC Authorization-Code flow with the identity provider, stores
// the resulting tokens in a server-side session — the browser holds only an
// opaque, httpOnly cookie — and proxies GraphQL requests to the federation
// router, injecting the session's access token so the browser never handles a
// JWT at all.
//
// This is where "login" lives. The subgraphs behind the router only ever verify
// a bearer token; they have no idea a login flow exists.
package bff

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/labstack/echo/v4"
	"golang.org/x/oauth2"

	"platform/internal/auth/session"
	"platform/internal/permissions"
	"platform/internal/users"
)

// refreshSkew is how long before an access token's expiry the BFF proactively
// refreshes it, so a token handed to a plugin frontend has usable lifetime left.
const refreshSkew = 45 * time.Second

const (
	sessionCookie = "platform_session"
	stateCookie   = "platform_oauth_state"
)

// Config configures the BFF edge.
type Config struct {
	IssuerURL    string // OIDC issuer (for discovery)
	ClientID     string // confidential Authorization-Code client
	ClientSecret string
	RedirectURL  string // this edge's /auth/callback URL
	RouterURL    string // federation router GraphQL endpoint
	AppRedirect  string // where to send the browser after login
}

// Edge is the backend-for-frontend HTTP surface (login / callback / logout /
// GraphQL proxy).
type Edge struct {
	oauth      *oauth2.Config
	sessions   *session.Service
	users      *users.Service
	pdp        permissions.PDP
	proxy      *httputil.ReverseProxy
	appURL     string
	endSession string // OIDC end_session_endpoint (RP-initiated logout), if advertised
}

// New performs OIDC discovery and builds the edge over the session + user
// services (the latter to mirror the IdP identity into the local users table)
// and the PDP (to snapshot the user's authorization entitlements at login).
func New(ctx context.Context, cfg Config, sess *session.Service, usr *users.Service, pdp permissions.PDP) (*Edge, error) {
	provider, err := oidc.NewProvider(ctx, cfg.IssuerURL)
	if err != nil {
		return nil, err
	}
	// Pull the RP-initiated-logout endpoint out of the discovery document
	// (go-oidc's Provider doesn't surface it directly). Empty if the IdP doesn't
	// advertise one, in which case logout just clears the local session.
	var disc struct {
		EndSessionEndpoint string `json:"end_session_endpoint"`
	}
	_ = provider.Claims(&disc)
	routerURL, err := url.Parse(cfg.RouterURL)
	if err != nil {
		return nil, err
	}
	proxy := httputil.NewSingleHostReverseProxy(routerURL)
	base := proxy.Director
	proxy.Director = func(r *http.Request) {
		base(r)
		r.URL.Path = routerURL.Path // the router serves GraphQL at its root
		r.Host = routerURL.Host
	}
	appURL := cfg.AppRedirect
	if appURL == "" {
		appURL = "/"
	}
	return &Edge{
		oauth: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Endpoint:     provider.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		},
		sessions:   sess,
		users:      usr,
		pdp:        pdp,
		proxy:      proxy,
		appURL:     appURL,
		endSession: disc.EndSessionEndpoint,
	}, nil
}

// Register mounts the BFF routes.
func (h *Edge) Register(e *echo.Echo) {
	e.GET("/auth/login", h.login)
	e.GET("/auth/callback", h.callback)
	// GET so the browser can navigate to it: logout is a redirect chain through
	// the IdP's end_session_endpoint, not a background call.
	e.GET("/auth/logout", h.logout)
	e.Any("/api/graphql", h.graphql)
}

// login starts the Authorization-Code flow: set a state cookie, redirect to the
// IdP's authorization endpoint.
func (h *Edge) login(c echo.Context) error {
	state := randToken()
	c.SetCookie(&http.Cookie{
		Name: stateCookie, Value: state, Path: "/",
		HttpOnly: true, MaxAge: 300, SameSite: http.SameSiteLaxMode,
	})
	return c.Redirect(http.StatusFound, h.oauth.AuthCodeURL(state))
}

// callback completes the flow: verify state, exchange the code for tokens,
// create a server-side session holding them, and set the opaque session cookie.
func (h *Edge) callback(c echo.Context) error {
	st, err := c.Cookie(stateCookie)
	if err != nil || st.Value == "" || st.Value != c.QueryParam("state") {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid oauth state")
	}
	tok, err := h.oauth.Exchange(c.Request().Context(), c.QueryParam("code"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadGateway, "token exchange failed")
	}
	// Ask the PDP (Keycloak Authorization Services) what this user is entitled
	// to, while the access token is fresh, and snapshot it onto the local user.
	// Best-effort: a PDP hiccup shouldn't block login — the user just lands with
	// no permissions until the next login. Roles remain the source of truth.
	perms, err := h.pdp.Entitlements(c.Request().Context(), tok.AccessToken)
	if err != nil {
		perms = nil
		c.Logger().Warnf("bff: entitlements: %v", err)
	}
	// Mirror the IdP identity into the local users table (satisfies the session
	// FK and gives the platform a local user record). authn stays the IdP's job.
	cl := claimsOf(tok.AccessToken)
	if _, err := h.users.UpsertIdentity(c.Request().Context(), users.UpsertInput{
		ID: cl.Sub, Username: cl.PreferredUsername, DisplayName: cl.Name,
		Email: cl.Email, Roles: cl.RealmAccess.Roles, Permissions: perms, TenantID: cl.Tenant,
	}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "user upsert failed")
	}
	rawIDToken, _ := tok.Extra("id_token").(string)
	sess, err := h.sessions.IssueWithTokens(
		c.Request().Context(), cl.Sub, tok.AccessToken, tok.RefreshToken, rawIDToken)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "session issue failed")
	}
	c.SetCookie(&http.Cookie{
		Name: sessionCookie, Value: sess.Token, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Expires: sess.ExpiresAt,
	})
	c.SetCookie(&http.Cookie{Name: stateCookie, Value: "", Path: "/", MaxAge: -1})
	return c.Redirect(http.StatusFound, h.appURL)
}

// logout ends both sessions: it revokes the local session + clears the cookie,
// then (RP-initiated logout) redirects the browser through the IdP's
// end_session_endpoint so the Keycloak SSO session ends too — otherwise the next
// "sign in" silently re-authenticates against the still-live IdP session. The
// stored id_token is passed as id_token_hint so Keycloak logs out without a
// confirmation prompt, and post_logout_redirect_uri brings the browser back to
// the app (which then renders the login page).
func (h *Edge) logout(c echo.Context) error {
	var idToken string
	if ck, err := c.Cookie(sessionCookie); err == nil && ck.Value != "" {
		if sess, verr := h.sessions.Validate(c.Request().Context(), ck.Value); verr == nil {
			idToken = sess.IDToken
		}
		_ = h.sessions.Revoke(c.Request().Context(), ck.Value)
	}
	c.SetCookie(&http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})

	// No IdP logout endpoint advertised — just return to the app.
	if h.endSession == "" {
		return c.Redirect(http.StatusFound, h.appURL)
	}

	u, err := url.Parse(h.endSession)
	if err != nil {
		return c.Redirect(http.StatusFound, h.appURL)
	}
	q := u.Query()
	q.Set("post_logout_redirect_uri", h.appURL)
	if idToken != "" {
		q.Set("id_token_hint", idToken)
	} else {
		// Without a hint Keycloak requires the client id to resolve the session.
		q.Set("client_id", h.oauth.ClientID)
	}
	u.RawQuery = q.Encode()
	return c.Redirect(http.StatusFound, u.String())
}

// graphql proxies to the router, attaching the session's access token so the
// request reaches the subgraphs as an authenticated bearer call.
func (h *Edge) graphql(c echo.Context) error {
	h.InjectSessionBearer(c)
	h.proxy.ServeHTTP(c.Response(), c.Request())
	return nil
}

// InjectSessionBearer strips any client-supplied Authorization header and, when
// the request carries a valid session cookie, replaces it with a fresh
// `Authorization: Bearer <access token>` from that session. This is the BFF
// pattern's core move: the browser holds only the opaque session cookie, and the
// platform injects the real (JWKS-verifiable) token server-side. Shared by the
// GraphQL proxy and the service gateway. Best-effort — no valid session → no
// header set, and the downstream service decides whether it requires auth (so
// no-auth plugins keep working for logged-out callers).
func (h *Edge) InjectSessionBearer(c echo.Context) {
	req := c.Request()
	req.Header.Del("Authorization")
	ck, err := c.Cookie(sessionCookie)
	if err != nil || ck.Value == "" {
		return
	}
	sess, err := h.sessions.Validate(req.Context(), ck.Value)
	if err != nil {
		return
	}
	if access, _, err := h.freshAccessToken(req.Context(), sess); err == nil && access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
}

// freshAccessToken returns the session's access token, refreshing it through the
// OAuth2 refresh-token grant when it's within refreshSkew of expiry. A rotated
// refresh token (some IdP configs rotate on use) is persisted back to the session
// so the next refresh still succeeds.
func (h *Edge) freshAccessToken(ctx context.Context, sess *session.Session) (string, time.Time, error) {
	exp := tokenExpiry(sess.AccessToken)
	if sess.AccessToken != "" && time.Until(exp) > refreshSkew {
		return sess.AccessToken, exp, nil
	}
	if sess.RefreshToken == "" {
		if sess.AccessToken != "" {
			return sess.AccessToken, exp, nil // best effort: no way to refresh
		}
		return "", time.Time{}, errors.New("no token to refresh")
	}
	// A past Expiry forces the TokenSource to redeem the refresh token immediately.
	src := h.oauth.TokenSource(ctx, &oauth2.Token{
		RefreshToken: sess.RefreshToken,
		Expiry:       time.Now().Add(-time.Minute),
	})
	tok, err := src.Token()
	if err != nil {
		return "", time.Time{}, err
	}
	refresh := tok.RefreshToken
	if refresh == "" {
		refresh = sess.RefreshToken // provider didn't rotate — keep the old one
	}
	rawID, _ := tok.Extra("id_token").(string)
	if rawID == "" {
		rawID = sess.IDToken
	}
	// Best-effort persist; even if it fails the caller still gets a valid token.
	_ = h.sessions.UpdateTokens(ctx, sess.Token, tok.AccessToken, refresh, rawID)
	return tok.AccessToken, tokenExpiry(tok.AccessToken), nil
}

// tokenExpiry reads the `exp` claim from a JWT without verifying it (the BFF
// obtained this token from the IdP over TLS). A zero time means "treat as expired".
func tokenExpiry(jwt string) time.Time {
	parts := strings.Split(jwt, ".")
	if len(parts) < 2 {
		return time.Time{}
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}
	}
	var c struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(payload, &c) != nil || c.Exp == 0 {
		return time.Time{}
	}
	return time.Unix(c.Exp, 0)
}

func randToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// idpClaims is the subset of token claims the BFF mirrors locally.
type idpClaims struct {
	Sub               string `json:"sub"`
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
	Email             string `json:"email"`
	Tenant            string `json:"tenant"`
	RealmAccess       struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
}

// claimsOf decodes a JWT's payload WITHOUT verifying it — used only to mirror
// the identity into the local DB. The services still verify the signature; the
// The edge just obtained this token from the IdP over TLS moments ago.
func claimsOf(jwt string) idpClaims {
	var c idpClaims
	parts := strings.Split(jwt, ".")
	if len(parts) < 2 {
		return c
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c
	}
	_ = json.Unmarshal(payload, &c)
	return c
}
