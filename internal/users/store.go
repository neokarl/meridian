// store.go — GORM-backed Postgres store for the users table.
// Schema is owned by the SQL migrations under migrations/; this store
// assumes the table already exists.
// Roles and permissions are persisted as JSONB via GORM's `serializer:json`
// to avoid the lib/pq array-type dependency.

package users

import (
	"platform/internal/store"

	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type userRow struct {
	ID           string    `gorm:"primaryKey;column:id"`
	Username     string    `gorm:"uniqueIndex;not null;column:username"`
	PasswordHash string    `gorm:"not null;column:password_hash"`
	DisplayName  string    `gorm:"not null;column:display_name"`
	Email        string    `gorm:"column:email"`
	Roles        []string  `gorm:"serializer:json;type:jsonb;not null;default:'[]';column:roles"`
	Permissions  []string  `gorm:"serializer:json;type:jsonb;not null;default:'[]';column:permissions"`
	TenantID     string    `gorm:"not null;column:tenant_id"`
	CreatedAt    time.Time `gorm:"not null;column:created_at;default:now()"`
	UpdatedAt    time.Time `gorm:"not null;column:updated_at;default:now()"`
}

func (userRow) TableName() string { return "users" }

type Store interface {
	Create(ctx context.Context, u *User) error
	Upsert(ctx context.Context, u *User) error
	GetByID(ctx context.Context, id string) (*User, error)
	GetByUsername(ctx context.Context, username string) (*User, error)
}

type PostgresStore struct {
	db *gorm.DB
}

func NewPostgresStore(db *gorm.DB) (*PostgresStore, error) {
	return &PostgresStore{db: db}, nil
}

func (s *PostgresStore) Create(ctx context.Context, u *User) error {
	row := toRow(u)
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		if store.IsUniqueViolation(err) {
			return ErrUsernameTaken
		}
		return err
	}
	*u = fromRow(row)
	return nil
}

// Upsert inserts or updates a user by id — used to mirror an IdP identity into
// the local users table on login.
func (s *PostgresStore) Upsert(ctx context.Context, u *User) error {
	row := toRow(u)
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"username", "display_name", "email", "roles", "permissions", "tenant_id", "updated_at"}),
	}).Create(&row).Error
}

func (s *PostgresStore) GetByID(ctx context.Context, id string) (*User, error) {
	var row userRow
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u := fromRow(row)
	return &u, nil
}

func (s *PostgresStore) GetByUsername(ctx context.Context, username string) (*User, error) {
	var row userRow
	if err := s.db.WithContext(ctx).Where("username = ?", username).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u := fromRow(row)
	return &u, nil
}

func toRow(u *User) userRow {
	return userRow{
		ID:           u.ID,
		Username:     u.Username,
		PasswordHash: u.PasswordHash,
		DisplayName:  u.DisplayName,
		Email:        u.Email,
		Roles:        u.Roles,
		Permissions:  u.Permissions,
		TenantID:     u.TenantID,
		CreatedAt:    u.CreatedAt,
		UpdatedAt:    u.UpdatedAt,
	}
}

func fromRow(r userRow) User {
	return User{
		ID:           r.ID,
		Username:     r.Username,
		PasswordHash: r.PasswordHash,
		DisplayName:  r.DisplayName,
		Email:        r.Email,
		Roles:        r.Roles,
		Permissions:  r.Permissions,
		TenantID:     r.TenantID,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
	}
}

// isUniqueViolation maps pgx/lib-pq unique constraint errors without dragging
// in either driver's error inspection package.
