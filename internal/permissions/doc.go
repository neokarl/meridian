// Package permissions is the platform's authorization seam — the Policy
// Decision Point (PDP) abstraction, per the CNCF IAM whitepaper's P*P model.
//
// The platform is a Policy Enforcement Point (PEP): it never contains policy
// logic; it asks a PDP "what may this subject do?" and enforces the answer.
// KeycloakPDP implements the PDP against Keycloak Authorization Services (RPT /
// UMA entitlements). Because call sites depend on the PDP interface — not
// Keycloak — the decision engine can later be swapped (Cedar for attribute
// conditions, OpenFGA for relationship/object-level) with no call-site changes.
//
// Roles + role→permission policy live in Keycloak (the IdP is the PIP for
// roles/attributes; Keycloak Authorization Services is the PDP + PAP). The
// HTTP client that talks to it is internal/keycloak, deliberately outside this
// package: a concrete identity-provider client living inside the seam meant to
// make it swappable is not a seam. Tenant isolation is enforced at the data
// layer, not here.
package permissions
