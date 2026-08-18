// identity.go — the resolved caller identity exposed to handlers via the auth
// middleware, and the Verifier abstraction that produces it from a credential.
//
// The browser edge's Verifier is SessionVerifier (opaque session cookie → user);
// see verifier.go. The service plane verifies JWTs with the framework verifier
// (github.com/neokarl/sdk-go/auth) instead.
package auth

import "context"

// Identity is the resolved user identity bound onto the request context.
type Identity struct {
	UserID      string
	DisplayName string
	Email       string
	TenantID    string
	Roles       []string
	Permissions []string
}

// Verifier converts a credential (session cookie / bearer) into an Identity.
type Verifier interface {
	Verify(ctx context.Context, token string) (*Identity, error)
}
