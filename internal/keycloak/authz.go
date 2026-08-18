// authz.go — provisioning the Keycloak Authorization Services model: scopes,
// resources, role policies and scope permissions. These are the primitives
// internal/permissions builds a service's declared authz contract out of.

package keycloak

import (
	"context"
	"fmt"
	"net/http"
)

// ensureAffirmative makes the resource server aggregate its permissions with
// ANY-grants-wins.
//
// Keycloak defaults a resource server to UNANIMOUS, which is wrong for the model
// every service declares: roles that overlap on a scope. With two roles granting
// "webtools.read" — a viewer and an operator — UNANIMOUS requires *both*
// permissions to grant, so holding either role alone is denied while a scope only
// one role grants still works. That asymmetry is invisible until a service ships
// its second role, and it reads as "reads are broken".
//
// Idempotent: it only writes when the strategy is not already AFFIRMATIVE.
func (a *Admin) EnsureAffirmative(ctx context.Context, rsUUID string) error {
	var rs map[string]any
	if err := a.do(ctx, http.MethodGet, a.rsPath(rsUUID, ""), nil, &rs); err != nil {
		return fmt.Errorf("resource server settings: %w", err)
	}
	if rs["decisionStrategy"] == "AFFIRMATIVE" {
		return nil
	}
	rs["decisionStrategy"] = "AFFIRMATIVE"
	if err := a.do(ctx, http.MethodPut, a.rsPath(rsUUID, ""), rs, nil); err != nil {
		return fmt.Errorf("set decision strategy: %w", err)
	}
	return nil
}

// --- Authorization Services resource-server objects -------------------------

func (a *Admin) rsPath(rsUUID, sub string) string {
	return "/clients/" + rsUUID + "/authz/resource-server" + sub
}

type kcNamed struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

func (a *Admin) EnsureScope(ctx context.Context, rs, name string) (string, error) {
	if id := a.findNamed(ctx, a.rsPath(rs, "/scope"), name, false); id != "" {
		return id, nil
	}
	var created kcNamed
	if err := a.do(ctx, http.MethodPost, a.rsPath(rs, "/scope"), kcNamed{Name: name}, &created); err != nil {
		return "", err
	}
	if created.ID != "" {
		return created.ID, nil
	}
	if id := a.findNamed(ctx, a.rsPath(rs, "/scope"), name, false); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("scope %q not found after create", name)
}

type kcResource struct {
	ID     string    `json:"_id,omitempty"`
	Name   string    `json:"name"`
	Type   string    `json:"type,omitempty"`
	Scopes []kcNamed `json:"scopes,omitempty"`
}

func (a *Admin) EnsureResource(ctx context.Context, rs, name, typ string, scopeNames []string) (string, error) {
	if id := a.findNamed(ctx, a.rsPath(rs, "/resource"), name, true); id != "" {
		return id, nil
	}
	scopes := make([]kcNamed, 0, len(scopeNames))
	for _, s := range scopeNames {
		scopes = append(scopes, kcNamed{Name: s})
	}
	var created kcResource
	if err := a.do(ctx, http.MethodPost, a.rsPath(rs, "/resource"), kcResource{Name: name, Type: typ, Scopes: scopes}, &created); err != nil {
		return "", err
	}
	if created.ID != "" {
		return created.ID, nil
	}
	if id := a.findNamed(ctx, a.rsPath(rs, "/resource"), name, true); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("resource %q not found after create", name)
}

func (a *Admin) EnsureRolePolicy(ctx context.Context, rs, name, roleName string) (string, error) {
	if id := a.findNamed(ctx, a.rsPath(rs, "/policy"), name, false); id != "" {
		return id, nil
	}
	role, err := a.role(ctx, roleName)
	if err != nil {
		return "", err
	}
	body := map[string]any{
		"name":  name,
		"logic": "POSITIVE",
		"roles": []map[string]any{{"id": role.ID, "required": true}},
	}
	var created kcNamed
	if err := a.do(ctx, http.MethodPost, a.rsPath(rs, "/policy/role"), body, &created); err != nil {
		return "", err
	}
	if created.ID != "" {
		return created.ID, nil
	}
	if id := a.findNamed(ctx, a.rsPath(rs, "/policy"), name, false); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("policy %q not found after create", name)
}

func (a *Admin) EnsureScopePermission(ctx context.Context, rs, name, resourceID string, scopeIDs, policyIDs []string) error {
	if id := a.findNamed(ctx, a.rsPath(rs, "/permission"), name, false); id != "" {
		return nil // exists; PAP edits handle updates
	}
	body := map[string]any{
		"name":             name,
		"resources":        []string{resourceID},
		"scopes":           scopeIDs,
		"policies":         policyIDs,
		"decisionStrategy": "AFFIRMATIVE",
	}
	return a.do(ctx, http.MethodPost, a.rsPath(rs, "/permission/scope"), body, nil)
}

// findNamed lists objects at path and returns the id of the one named name.
// Resources key their id as "_id"; everything else as "id".
func (a *Admin) findNamed(ctx context.Context, path, name string, resource bool) string {
	if resource {
		var list []kcResource
		if err := a.do(ctx, http.MethodGet, path, nil, &list); err != nil {
			return ""
		}
		for _, r := range list {
			if r.Name == name {
				return r.ID
			}
		}
		return ""
	}
	var list []kcNamed
	if err := a.do(ctx, http.MethodGet, path, nil, &list); err != nil {
		return ""
	}
	for _, o := range list {
		if o.Name == name {
			return o.ID
		}
	}
	return ""
}
