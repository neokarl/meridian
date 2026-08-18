// store.go — GORM-backed Postgres store for the tenants table. Schema is
// owned by the SQL migrations under migrations/; this store assumes the
// table already exists.
package tenants

import (
	"platform/internal/store"

	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

type tenantRow struct {
	ID        string    `gorm:"primaryKey;column:id"`
	Name      string    `gorm:"not null;column:name"`
	Slug      string    `gorm:"uniqueIndex;not null;column:slug"`
	Status    string    `gorm:"not null;column:status;default:'active'"`
	CreatedAt time.Time `gorm:"not null;column:created_at;default:now()"`
	UpdatedAt time.Time `gorm:"not null;column:updated_at;default:now()"`
}

func (tenantRow) TableName() string { return "tenants" }

type Store interface {
	Create(ctx context.Context, t *Tenant) error
	GetByID(ctx context.Context, id string) (*Tenant, error)
	GetBySlug(ctx context.Context, slug string) (*Tenant, error)
	List(ctx context.Context) ([]Tenant, error)
	UpdateStatus(ctx context.Context, id, status string) (*Tenant, error)
}

type PostgresStore struct {
	db *gorm.DB
}

func NewPostgresStore(db *gorm.DB) (*PostgresStore, error) {
	return &PostgresStore{db: db}, nil
}

func (s *PostgresStore) Create(ctx context.Context, t *Tenant) error {
	row := toRow(t)
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		if store.IsUniqueViolation(err) {
			return ErrSlugTaken
		}
		return err
	}
	*t = fromRow(row)
	return nil
}

func (s *PostgresStore) GetByID(ctx context.Context, id string) (*Tenant, error) {
	return s.first(ctx, "id = ?", id)
}

func (s *PostgresStore) GetBySlug(ctx context.Context, slug string) (*Tenant, error) {
	return s.first(ctx, "slug = ?", slug)
}

func (s *PostgresStore) first(ctx context.Context, query string, arg any) (*Tenant, error) {
	var row tenantRow
	if err := s.db.WithContext(ctx).Where(query, arg).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	t := fromRow(row)
	return &t, nil
}

func (s *PostgresStore) List(ctx context.Context) ([]Tenant, error) {
	var rows []tenantRow
	if err := s.db.WithContext(ctx).Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]Tenant, 0, len(rows))
	for _, r := range rows {
		out = append(out, fromRow(r))
	}
	return out, nil
}

func (s *PostgresStore) UpdateStatus(ctx context.Context, id, status string) (*Tenant, error) {
	res := s.db.WithContext(ctx).Model(&tenantRow{}).
		Where("id = ?", id).
		Updates(map[string]any{"status": status, "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return s.GetByID(ctx, id)
}

func toRow(t *Tenant) tenantRow {
	return tenantRow{
		ID: t.ID, Name: t.Name, Slug: t.Slug, Status: t.Status,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func fromRow(r tenantRow) Tenant {
	return Tenant{
		ID: r.ID, Name: r.Name, Slug: r.Slug, Status: r.Status,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}
