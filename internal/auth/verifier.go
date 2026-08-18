// verifier.go — the browser edge's Verifier: resolves an opaque session token to
// a full Identity (token → session → user). Wired in as the platform's
// oidc-style Verifier so every authenticated request is resolved against the
// database.
package auth

import (
	"platform/internal/auth/session"

	"context"

	"platform/internal/users"
)

type SessionVerifier struct {
	sessions *session.Service
	users    *users.Service
}

func NewSessionVerifier(s *session.Service, u *users.Service) *SessionVerifier {
	return &SessionVerifier{sessions: s, users: u}
}

func (v *SessionVerifier) Verify(ctx context.Context, token string) (*Identity, error) {
	sess, err := v.sessions.Validate(ctx, token)
	if err != nil {
		return nil, err
	}
	u, err := v.users.GetByID(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}
	return &Identity{
		UserID:      u.ID,
		DisplayName: u.DisplayName,
		Email:       u.Email,
		TenantID:    u.TenantID,
		Roles:       u.Roles,
		Permissions: u.Permissions,
	}, nil
}
