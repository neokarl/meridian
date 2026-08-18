package tenants

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Service is the business surface for tenant lifecycle. Handlers/gRPC adapters
// stay thin and delegate here.
type Service struct {
	store Store
}

func NewService(store Store) *Service { return &Service{store: store} }

// New builds the tenant service backed by a Postgres store. Construction is the
// service's own responsibility; the composition root just calls this.
func New(db *gorm.DB) (*Service, error) {
	store, err := NewPostgresStore(db)
	if err != nil {
		return nil, err
	}
	return NewService(store), nil
}

// Create makes a tenant, deriving a slug from the name when none is given.
func (s *Service) Create(ctx context.Context, in CreateInput) (*Tenant, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrInvalid
	}
	slug := slugify(in.Slug)
	if slug == "" {
		slug = slugify(name)
	}
	if slug == "" {
		return nil, ErrInvalid
	}
	now := time.Now().UTC()
	t := &Tenant{
		ID:        uuid.NewString(),
		Name:      name,
		Slug:      slug,
		Status:    StatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.store.Create(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Service) GetByID(ctx context.Context, id string) (*Tenant, error) {
	return s.store.GetByID(ctx, id)
}

func (s *Service) GetBySlug(ctx context.Context, slug string) (*Tenant, error) {
	return s.store.GetBySlug(ctx, slug)
}

func (s *Service) List(ctx context.Context) ([]Tenant, error) {
	return s.store.List(ctx)
}

func (s *Service) SetStatus(ctx context.Context, id, status string) (*Tenant, error) {
	if status != StatusActive && status != StatusSuspended {
		return nil, ErrInvalid
	}
	return s.store.UpdateStatus(ctx, id, status)
}

// EnsureDefault upserts the implicit default tenant on boot so existing
// single-tenant data keeps a valid home as multi-tenancy comes online.
func (s *Service) EnsureDefault(ctx context.Context, id string) error {
	if _, err := s.store.GetBySlug(ctx, id); err == nil {
		return nil
	}
	now := time.Now().UTC()
	t := &Tenant{ID: id, Name: "Default", Slug: id, Status: StatusActive, CreatedAt: now, UpdatedAt: now}
	if err := s.store.Create(ctx, t); err != nil && err != ErrSlugTaken {
		return err
	}
	return nil
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}
