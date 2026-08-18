// Package keycloak is a thin client for the Keycloak Admin and Authorization
// Services APIs, authenticated as the platform service account.
//
// It lives outside internal/permissions on purpose. That package defines the
// PDP seam the platform is meant to be able to swap; keeping a concrete
// identity-provider HTTP client inside it made the seam decorative.
package keycloak

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Admin is the Keycloak Admin API client. It is the write side of the
// authorization model: it provisions each service's roles and Authorization
// Services model on install, and backs the admin pages (roles, users,
// assignment) — the PAP.
type Admin struct {
	tokenEndpoint string // {issuer}/protocol/openid-connect/token
	adminBase     string // {kcBase}/admin/realms/{realm}
	clientID      string // service-account client (also the authz resource server)
	clientSecret  string
	http          *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time
	rsUUID  string // cached resource-server client UUID
}

// NewAdmin derives the endpoints from the OIDC issuer (…/realms/{realm}).
func New(issuer, clientID, clientSecret string) *Admin {
	issuer = strings.TrimRight(issuer, "/")
	kcBase := issuer
	realm := ""
	if i := strings.Index(issuer, "/realms/"); i >= 0 {
		kcBase = issuer[:i]
		realm = issuer[i+len("/realms/"):]
	}
	return &Admin{
		tokenEndpoint: issuer + "/protocol/openid-connect/token",
		adminBase:     kcBase + "/admin/realms/" + realm,
		clientID:      clientID,
		clientSecret:  clientSecret,
		http:          &http.Client{Timeout: 15 * time.Second},
	}
}

func (a *Admin) accessToken(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token != "" && time.Now().Before(a.expires) {
		return a.token, nil
	}
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {a.clientID}, "client_secret": {a.clientSecret}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, a.tokenEndpoint, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("kcadmin: token: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", fmt.Errorf("kcadmin: token status %d: %s", resp.StatusCode, b)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	a.token = out.AccessToken
	a.expires = time.Now().Add(time.Duration(out.ExpiresIn-30) * time.Second)
	return a.token, nil
}

// do performs an authenticated admin request; out (if non-nil) receives the
// decoded JSON body. 2xx is success; 409 (already exists) is treated as success
// so provisioning is idempotent.
func (a *Admin) do(ctx context.Context, method, path string, in, out any) error {
	tok, err := a.accessToken(ctx)
	if err != nil {
		return err
	}
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.adminBase+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return fmt.Errorf("kcadmin: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		io.Copy(io.Discard, resp.Body)
		return nil // idempotent: already exists
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("kcadmin: %s %s: status %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	io.Copy(io.Discard, resp.Body)
	return nil
}

// resourceServerUUID resolves (and caches) the authz resource-server client's
// internal UUID from its clientId.
func (a *Admin) ResourceServerUUID(ctx context.Context) (string, error) {
	a.mu.Lock()
	if a.rsUUID != "" {
		u := a.rsUUID
		a.mu.Unlock()
		return u, nil
	}
	a.mu.Unlock()
	var clients []struct {
		ID string `json:"id"`
	}
	if err := a.do(ctx, http.MethodGet, "/clients?clientId="+url.QueryEscape(a.clientID), nil, &clients); err != nil {
		return "", err
	}
	if len(clients) == 0 {
		return "", fmt.Errorf("kcadmin: resource-server client %q not found", a.clientID)
	}
	a.mu.Lock()
	a.rsUUID = clients[0].ID
	a.mu.Unlock()
	return clients[0].ID, nil
}

// --- realm roles (RBAC + composites) ----------------------------------------

type Role struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Composite   bool   `json:"composite,omitempty"`
}

func (a *Admin) ListRoles(ctx context.Context) ([]Role, error) {
	var roles []Role
	err := a.do(ctx, http.MethodGet, "/roles", nil, &roles)
	return roles, err
}

func (a *Admin) EnsureRole(ctx context.Context, name, description string) error {
	return a.do(ctx, http.MethodPost, "/roles", Role{Name: name, Description: description}, nil)
}

// DeleteRole removes a realm role AND its authz artifacts (grant permission +
// role policy). Cleaning those up matters: a role policy left pointing at a
// deleted role is a dangling reference that breaks RPT evaluation for everyone.
func (a *Admin) DeleteRole(ctx context.Context, name string) error {
	a.deleteRoleAuthz(ctx, name) // best-effort; must precede the role delete
	return a.do(ctx, http.MethodDelete, "/roles/"+url.PathEscape(name), nil, nil)
}

// deleteRoleAuthz removes a role's grant permission then its role policy (that
// order — Keycloak won't delete a policy still referenced by a permission).
func (a *Admin) deleteRoleAuthz(ctx context.Context, roleName string) {
	rs, err := a.ResourceServerUUID(ctx)
	if err != nil {
		return
	}
	if id := a.findNamed(ctx, a.rsPath(rs, "/permission"), grantPermissionName(roleName), false); id != "" {
		a.do(ctx, http.MethodDelete, a.rsPath(rs, "/policy/"+url.PathEscape(id)), nil, nil)
	}
	if id := a.findNamed(ctx, a.rsPath(rs, "/policy"), roleName+"-policy", false); id != "" {
		a.do(ctx, http.MethodDelete, a.rsPath(rs, "/policy/"+url.PathEscape(id)), nil, nil)
	}
}

func (a *Admin) RoleComposites(ctx context.Context, name string) ([]Role, error) {
	var roles []Role
	err := a.do(ctx, http.MethodGet, "/roles/"+url.PathEscape(name)+"/composites", nil, &roles)
	return roles, err
}

// SetRoleComposites makes name a composite whose children are exactly childNames
// (adds missing, removes extra) — the "inherit permissions from another role"
// feature.
func (a *Admin) SetRoleComposites(ctx context.Context, name string, childNames []string) error {
	current, err := a.RoleComposites(ctx, name)
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, c := range childNames {
		want[c] = true
	}
	have := map[string]Role{}
	for _, c := range current {
		have[c.Name] = c
	}
	var toAdd []Role
	for _, c := range childNames {
		if _, ok := have[c]; !ok {
			r, err := a.role(ctx, c)
			if err != nil {
				return err
			}
			toAdd = append(toAdd, *r)
		}
	}
	var toRemove []Role
	for n, r := range have {
		if !want[n] {
			toRemove = append(toRemove, r)
		}
	}
	if len(toAdd) > 0 {
		if err := a.do(ctx, http.MethodPost, "/roles/"+url.PathEscape(name)+"/composites", toAdd, nil); err != nil {
			return err
		}
	}
	if len(toRemove) > 0 {
		if err := a.do(ctx, http.MethodDelete, "/roles/"+url.PathEscape(name)+"/composites", toRemove, nil); err != nil {
			return err
		}
	}
	return nil
}

func (a *Admin) role(ctx context.Context, name string) (*Role, error) {
	var r Role
	err := a.do(ctx, http.MethodGet, "/roles/"+url.PathEscape(name), nil, &r)
	return &r, err
}

// --- users + role assignment ------------------------------------------------

type User struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email,omitempty"`
	FirstName string `json:"firstName,omitempty"`
	LastName  string `json:"lastName,omitempty"`
	Enabled   bool   `json:"enabled"`
}

func (a *Admin) ListUsers(ctx context.Context, search string) ([]User, error) {
	q := "/users?max=200"
	if search != "" {
		q += "&search=" + url.QueryEscape(search)
	}
	var users []User
	err := a.do(ctx, http.MethodGet, q, nil, &users)
	return users, err
}

func (a *Admin) UserRoles(ctx context.Context, userID string) ([]Role, error) {
	var roles []Role
	err := a.do(ctx, http.MethodGet, "/users/"+url.PathEscape(userID)+"/role-mappings/realm", nil, &roles)
	return roles, err
}

func (a *Admin) AssignRoles(ctx context.Context, userID string, roleNames []string) error {
	roles, err := a.rolesByName(ctx, roleNames)
	if err != nil {
		return err
	}
	return a.do(ctx, http.MethodPost, "/users/"+url.PathEscape(userID)+"/role-mappings/realm", roles, nil)
}

func (a *Admin) UnassignRoles(ctx context.Context, userID string, roleNames []string) error {
	roles, err := a.rolesByName(ctx, roleNames)
	if err != nil {
		return err
	}
	return a.do(ctx, http.MethodDelete, "/users/"+url.PathEscape(userID)+"/role-mappings/realm", roles, nil)
}

func (a *Admin) rolesByName(ctx context.Context, names []string) ([]Role, error) {
	out := make([]Role, 0, len(names))
	for _, n := range names {
		r, err := a.role(ctx, n)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, nil
}
