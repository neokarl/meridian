// Package auth is the platform's authentication boundary: it turns whatever
// credential a request carries into a known caller, or refuses it.
//
// The browser and the service plane authenticate differently, and keeping them
// apart is the point of the design:
//
//   - The browser holds an opaque session cookie and never sees a token. The
//     [SessionVerifier] resolves that cookie to a local user.
//   - The service plane — gRPC peers, the GraphQL subgraph, the Postgres token
//     validator — presents a real issuer-signed JWT, verified against the
//     issuer's JWKS by the SDK's verifier.
//
// Three concerns that used to live in this package now have their own, because
// one package holding all of them meant no package doc could describe any of
// them honestly:
//
//	auth/session    issuing and resolving opaque session tokens
//	auth/bff        the OIDC login edge and GraphQL proxy — where "login" happens
//	auth/validator  the gRPC TokenValidator the Postgres OAuth module calls
//
// What remains here is the boundary itself: the echo middleware, the verifier
// interface every caller depends on, and the /auth/me handler.
package auth
