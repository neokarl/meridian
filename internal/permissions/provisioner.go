package permissions

import (
	"context"
	"fmt"

	"github.com/neokarl/sdk-go/contracts"

	"platform/internal/keycloak"
)

// Provisioner writes a service's declared authz into Keycloak Authorization
// Services on install: the service's scopes (actions), one resource named after
// the service that owns them, and — per declared role — a realm role, a role
// policy, and a scope permission granting that role its scopes. Idempotent, so
// re-installing (or installing over an existing model) is safe.
type Provisioner struct{ admin *keycloak.Admin }

func NewProvisioner(admin *keycloak.Admin) *Provisioner { return &Provisioner{admin: admin} }

// ProvisionAuthz provisions a service's authz contract. serviceID names the
// resource; a nil/empty authz is a no-op.
func (p *Provisioner) ProvisionAuthz(ctx context.Context, serviceID string, az *contracts.ServiceAuthz) error {
	if az == nil || (len(az.Scopes) == 0 && len(az.Roles) == 0) {
		return nil
	}
	a := p.admin
	rs, err := a.ResourceServerUUID(ctx)
	if err != nil {
		return err
	}
	if err := a.EnsureAffirmative(ctx, rs); err != nil {
		return err
	}

	scopeID := map[string]string{}
	for _, s := range az.Scopes {
		id, err := a.EnsureScope(ctx, rs, s)
		if err != nil {
			return fmt.Errorf("scope %q: %w", s, err)
		}
		scopeID[s] = id
	}

	resID, err := a.EnsureResource(ctx, rs, serviceID, "urn:platform:resource:"+serviceID, az.Scopes)
	if err != nil {
		return fmt.Errorf("resource %q: %w", serviceID, err)
	}

	for _, r := range az.Roles {
		if err := a.EnsureRole(ctx, r.Name, r.Description); err != nil {
			return fmt.Errorf("role %q: %w", r.Name, err)
		}
		polID, err := a.EnsureRolePolicy(ctx, rs, r.Name+"-policy", r.Name)
		if err != nil {
			return fmt.Errorf("policy for %q: %w", r.Name, err)
		}
		var grantIDs []string
		for _, g := range r.Grants {
			if id, ok := scopeID[g]; ok {
				grantIDs = append(grantIDs, id)
			}
		}
		if len(grantIDs) == 0 {
			continue
		}
		if err := a.EnsureScopePermission(ctx, rs, serviceID+": "+r.Name, resID, grantIDs, []string{polID}); err != nil {
			return fmt.Errorf("permission for %q: %w", r.Name, err)
		}
	}
	return nil
}
