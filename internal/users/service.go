package users

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type Service struct {
	store Store
}

func NewService(store Store) *Service { return &Service{store: store} }

// New builds the user service backed by a Postgres store. The composition root
// calls this so it never wires the store itself — construction is the service's
// own responsibility.
func New(db *gorm.DB) (*Service, error) {
	store, err := NewPostgresStore(db)
	if err != nil {
		return nil, err
	}
	return NewService(store), nil
}

type CreateInput struct {
	Username    string
	Password    string
	DisplayName string
	Email       string
	Roles       []string
	Permissions []string
	TenantID    string
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*User, error) {
	if in.Username == "" || in.Password == "" || in.DisplayName == "" || in.TenantID == "" {
		return nil, errors.New("username, password, displayName, and tenantId are required")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	u := &User{
		ID:           uuid.NewString(),
		Username:     in.Username,
		PasswordHash: string(hash),
		DisplayName:  in.DisplayName,
		Email:        in.Email,
		Roles:        in.Roles,
		Permissions:  in.Permissions,
		TenantID:     in.TenantID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.store.Create(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// UpsertInput mirrors an external (IdP) identity into the local users table.
type UpsertInput struct {
	ID          string
	Username    string
	DisplayName string
	Email       string
	Roles       []string
	// Permissions is the resolved authorization snapshot (from the PDP) at login
	// time — cached on the user for UI-gating and coarse enforcement. Roles are
	// the source of truth (from the IdP); permissions are derived.
	Permissions []string
	TenantID    string
}

// UpsertIdentity creates or updates a user from a verified IdP identity (no
// local password — authentication is the IdP's job). Keyed by ID (the subject).
func (s *Service) UpsertIdentity(ctx context.Context, in UpsertInput) (*User, error) {
	if in.ID == "" {
		return nil, errors.New("id is required")
	}
	if in.TenantID == "" {
		in.TenantID = "default"
	}
	if in.DisplayName == "" {
		in.DisplayName = in.Username
	}
	now := time.Now().UTC()
	u := &User{
		ID:          in.ID,
		Username:    in.Username,
		DisplayName: in.DisplayName,
		Email:       in.Email,
		Roles:       in.Roles,
		Permissions: in.Permissions,
		TenantID:    in.TenantID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.store.Upsert(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// Authenticate verifies username + password and returns the user. Returns
// ErrInvalidCredentials for both unknown user and bad password — never leak
// which one was wrong, to slow username enumeration attacks.
func (s *Service) Authenticate(ctx context.Context, username, password string) (*User, error) {
	u, err := s.store.GetByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Run a dummy compare so timing roughly matches the happy path.
			_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$invalidinvalidinvalidinvalidinvalidinvalidinvalidinvalid"), []byte(password))
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, ErrInvalidCredentials
	}
	return u, nil
}

func (s *Service) GetByID(ctx context.Context, id string) (*User, error) {
	return s.store.GetByID(ctx, id)
}

func (s *Service) GetByUsername(ctx context.Context, username string) (*User, error) {
	return s.store.GetByUsername(ctx, username)
}
