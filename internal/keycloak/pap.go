package keycloak

import (
	"context"
	"net/http"
	"net/url"
)

// pap.go — Policy Administration Point operations: reading the permission
// universe and reading/writing what a role grants. Backs the Roles &
// Permissions admin page. A role's grants are modelled as a single
// resource-agnostic scope permission named "<role> grants" bound to the role's
// policy, so admins edit one grant set per role.

// ListScopes returns every action (scope) defined across installed services —
// the assignable permission universe for the PAP.
func (a *Admin) ListScopes(ctx context.Context) ([]string, error) {
	rs, err := a.ResourceServerUUID(ctx)
	if err != nil {
		return nil, err
	}
	var list []kcNamed
	if err := a.do(ctx, http.MethodGet, a.rsPath(rs, "/scope"), nil, &list); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, s.Name)
	}
	return out, nil
}

func grantPermissionName(role string) string { return role + " grants" }

// RoleGrants returns the scopes granted to a role via its grant permission.
func (a *Admin) RoleGrants(ctx context.Context, roleName string) ([]string, error) {
	rs, err := a.ResourceServerUUID(ctx)
	if err != nil {
		return nil, err
	}
	permID := a.findNamed(ctx, a.rsPath(rs, "/permission"), grantPermissionName(roleName), false)
	if permID == "" {
		return []string{}, nil
	}
	var scopes []kcNamed
	if err := a.do(ctx, http.MethodGet, a.rsPath(rs, "/permission/scope/"+permID+"/scopes"), nil, &scopes); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(scopes))
	for _, s := range scopes {
		out = append(out, s.Name)
	}
	return out, nil
}

// SetRoleGrants makes a role grant exactly scopeNames — ensuring the role
// policy and upserting the role's (resource-agnostic) scope permission. Used by
// the PAP for both service-provisioned and admin-authored custom roles.
func (a *Admin) SetRoleGrants(ctx context.Context, roleName string, scopeNames []string) error {
	rs, err := a.ResourceServerUUID(ctx)
	if err != nil {
		return err
	}
	polID, err := a.EnsureRolePolicy(ctx, rs, roleName+"-policy", roleName)
	if err != nil {
		return err
	}
	scopeIDs := make([]string, 0, len(scopeNames))
	for _, s := range scopeNames {
		id, err := a.EnsureScope(ctx, rs, s)
		if err != nil {
			return err
		}
		scopeIDs = append(scopeIDs, id)
	}
	name := grantPermissionName(roleName)
	body := map[string]any{
		"name":             name,
		"scopes":           scopeIDs,
		"policies":         []string{polID},
		"decisionStrategy": "AFFIRMATIVE",
	}
	if id := a.findNamed(ctx, a.rsPath(rs, "/permission"), name, false); id != "" {
		return a.do(ctx, http.MethodPut, a.rsPath(rs, "/permission/scope/"+url.PathEscape(id)), body, nil)
	}
	return a.do(ctx, http.MethodPost, a.rsPath(rs, "/permission/scope"), body, nil)
}
