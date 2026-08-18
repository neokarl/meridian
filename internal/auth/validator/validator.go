// Package validator serves the gRPC TokenValidator that the Postgres OAuth
// module calls to verify a bearer token before allowing a database connection.
//
// It is a thin adapter over the SDK's JWKS verifier: Postgres cannot fetch a
// JWKS or parse a JWT, so it asks the platform whether a token is good and who
// it belongs to.
package validator

import (
	"context"

	sdkauth "github.com/neokarl/sdk-go/auth"
	authv1 "platform/clients/auth/v1"
)

// Server adapts the framework verifier to the TokenValidator service.
type Server struct {
	authv1.UnimplementedTokenValidatorServer
	verifier *sdkauth.Verifier
}

// NewServer builds the validator gRPC adapter over the JWKS verifier.
func New(v *sdkauth.Verifier) *Server {
	return &Server{verifier: v}
}

// Validate verifies the token's signature/issuer/expiry and reports whether it
// may log in as the requested role. A verification failure is returned in the
// response `error` (not a gRPC error) so postgres can distinguish "invalid
// token" from "transport broke".
func (s *Server) Validate(ctx context.Context, req *authv1.ValidateRequest) (*authv1.ValidateResponse, error) {
	id, err := s.verifier.Verify(ctx, req.GetToken())
	if err != nil {
		return &authv1.ValidateResponse{Error: "verify: " + err.Error()}, nil
	}
	return &authv1.ValidateResponse{
		Authorized: roleAuthorized(id, req.GetRole()),
		AuthnId:    authnID(id),
	}, nil
}

// roleAuthorized is the current policy: a token may assume a Postgres role if
// the role appears among its realm roles or scopes. This is the seam Phase 3
// replaces with the manifest-declared, admin-approved grant model.
func roleAuthorized(id *sdkauth.Identity, role string) bool {
	if role == "" {
		return false
	}
	for _, r := range id.Roles {
		if r == role {
			return true
		}
	}
	for _, sc := range id.Scopes {
		if sc == role {
			return true
		}
	}
	return false
}

// authnID is the identity postgres records (and, with delegate_ident_mapping,
// trusts). Prefer the stable subject; fall back to the username.
func authnID(id *sdkauth.Identity) string {
	if id.Subject != "" {
		return id.Subject
	}
	return id.Username
}
