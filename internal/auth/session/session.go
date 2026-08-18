// Package session issues and resolves opaque session tokens: random 32-byte
// values, URL-base64-encoded, stored server-side and looked up on every
// request.
//
// Simpler to reason about than a JWT — revocation is a single row delete — at
// the cost of a database round-trip per authenticated request. The browser
// holds one of these in an httpOnly cookie and never sees a token; the BFF
// login edge issues them, and auth.SessionVerifier resolves them to a user.
package session

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"time"

	"gorm.io/gorm"
)

type Session struct {
	Token     string    `json:"token"`
	UserID    string    `json:"userId"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
	// AccessToken/RefreshToken hold the IdP tokens for the BFF pattern: the
	// browser keeps only the opaque session Token (cookie); the gateway looks up
	// the session and forwards AccessToken to services.
	AccessToken  string `json:"-"`
	RefreshToken string `json:"-"`
	// IDToken is the IdP ID token, kept so logout can pass it as id_token_hint to
	// the OIDC end_session_endpoint (RP-initiated logout).
	IDToken string `json:"-"`
}

func (s Session) Expired(now time.Time) bool { return !now.Before(s.ExpiresAt) }

var (
	ErrSessionNotFound = errors.New("session not found")
	ErrSessionExpired  = errors.New("session expired")
)

const DefaultSessionTTL = 24 * time.Hour

// Service issues and validates opaque session tokens.
type Service struct {
	store sessionStore
	ttl   time.Duration
}

func newService(store sessionStore, ttl time.Duration) *Service {
	if ttl == 0 {
		ttl = DefaultSessionTTL
	}
	return &Service{store: store, ttl: ttl}
}

// NewService builds the session service backed by a Postgres store, using
// DefaultSessionTTL.
func New(db *gorm.DB) (*Service, error) {
	store, err := newSessionPostgresStore(db)
	if err != nil {
		return nil, err
	}
	return newService(store, DefaultSessionTTL), nil
}

// Issue creates a session for userID, stores it, and returns it.
func (s *Service) Issue(ctx context.Context, userID string) (*Session, error) {
	return s.IssueWithTokens(ctx, userID, "", "", "")
}

// IssueWithTokens creates a session that also carries the IdP tokens (the BFF
// pattern): the browser holds only the opaque session token; the gateway
// forwards accessToken to services on the user's behalf, and idToken is kept for
// RP-initiated logout (id_token_hint).
func (s *Service) IssueWithTokens(ctx context.Context, userID, accessToken, refreshToken, idToken string) (*Session, error) {
	token, err := generateToken()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	sess := &Session{
		Token:        token,
		UserID:       userID,
		ExpiresAt:    now.Add(s.ttl),
		CreatedAt:    now,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		IDToken:      idToken,
	}
	if err := s.store.Create(ctx, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// Validate looks up a session by token, refuses expired ones, and returns it.
func (s *Service) Validate(ctx context.Context, token string) (*Session, error) {
	sess, err := s.store.Get(ctx, token)
	if err != nil {
		return nil, err
	}
	if sess.Expired(time.Now().UTC()) {
		// Best-effort cleanup; ignore deletion errors.
		_ = s.store.Delete(ctx, token)
		return nil, ErrSessionExpired
	}
	return sess, nil
}

func (s *Service) Revoke(ctx context.Context, token string) error {
	return s.store.Delete(ctx, token)
}

// UpdateTokens persists refreshed IdP tokens onto an existing session — used when
// the BFF refreshes a near-expired access token via the stored refresh token (the
// refresh token may itself rotate, so it must be written back).
func (s *Service) UpdateTokens(ctx context.Context, token, access, refresh, id string) error {
	return s.store.UpdateTokens(ctx, token, access, refresh, id)
}

func generateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
