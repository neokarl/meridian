package permissions

import "context"

// PDP is the Policy Decision Point seam. Implementations resolve what a subject
// is permitted to do; the platform (the PEP) depends only on this interface, so
// the engine behind it (Keycloak now; Cedar/OpenFGA/in-Go later) is swappable.
type PDP interface {
	// Entitlements returns the permission strings the PDP grants to the bearer
	// of accessToken. For Keycloak this is the RPT: the user's roles are
	// resolved against the resource server's permissions and returned as a flat
	// scope list (e.g. "platform.admin", "engagement:read"). Snapshotted at
	// login for UI-gating and coarse enforcement.
	//
	// A later Authorize(ctx, subject, action, resource) will join this seam for
	// per-request, resource/attribute-conditioned decisions.
	Entitlements(ctx context.Context, accessToken string) ([]string, error)
}
