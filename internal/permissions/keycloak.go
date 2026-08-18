package permissions

import (
	"context"
	"fmt"
	"time"

	sdkauth "github.com/neokarl/sdk-go/auth"
)

// KeycloakPDP resolves entitlements from Keycloak Authorization Services via the
// UMA "requesting party token" (RPT) grant: it asks Keycloak, on the user's
// behalf, which resource-server permissions their roles grant.
//
// The exchange itself lives in github.com/neokarl/sdk-go/auth, because plugins need it too —
// a plugin authorizing its own routes must resolve the same scopes, and it
// cannot import this package. This type keeps the host's PDP seam and delegates,
// so there is one implementation rather than two that can drift.
type KeycloakPDP struct {
	verifier *sdkauth.Verifier
	err      error // deferred: construction failure surfaces on first use
}

// NewKeycloakPDP builds the PDP over the issuer URL (the OIDC realm) and the
// resource-server client id that owns the Authorization Services model.
// It performs OIDC discovery, so the call is bounded: an identity provider that
// is slow or still starting must not hold up the platform's boot. A failure here
// is remembered and returned from Entitlements instead.
func NewKeycloakPDP(issuer, audience string) *KeycloakPDP {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	v, err := sdkauth.New(ctx, sdkauth.Config{
		IssuerURL:      issuer,
		ResourceServer: audience,
	})
	if err != nil {
		return &KeycloakPDP{err: fmt.Errorf("permissions: keycloak pdp: %w", err)}
	}
	return &KeycloakPDP{verifier: v}
}

// Entitlements returns the permission scopes Keycloak grants the bearer.
func (k *KeycloakPDP) Entitlements(ctx context.Context, accessToken string) ([]string, error) {
	if k.err != nil {
		return nil, k.err
	}
	return k.verifier.Entitlements(ctx, accessToken)
}
