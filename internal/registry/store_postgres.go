// store_postgres.go — GORM-backed implementation of Store. Composite PK
// (tenant_id, service_id); manifest lives in a JSONB column.
//
// Schema is owned by the SQL migrations under migrations/; this store assumes
// the tenants + services tables already exist.

package registry

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/neokarl/sdk-go/contracts"
)

type serviceRow struct {
	TenantID    string    `gorm:"primaryKey;column:tenant_id"`
	ServiceID   string    `gorm:"primaryKey;column:service_id"`
	Manifest    []byte    `gorm:"type:jsonb;not null;column:manifest"`
	Stage       string    `gorm:"not null;column:stage"`
	Enabled     bool      `gorm:"not null;column:enabled"`
	InstalledAt time.Time `gorm:"not null;column:installed_at;default:now()"`
	UpdatedAt   time.Time `gorm:"not null;column:updated_at;default:now()"`
	LastError   string    `gorm:"column:last_error"`
}

func (serviceRow) TableName() string { return "services" }

// PostgresStore implements Store backed by Postgres via GORM.
type PostgresStore struct {
	db *gorm.DB
}

// NewPostgresStore builds the store. The schema (tenants + services tables)
// is owned by the SQL migrations under migrations/ — run `cmd/migrate`
// before boot. The default tenant is ensured separately by the tenants
// service (EnsureDefault) so the services FK has someone to reference.
func NewPostgresStore(db *gorm.DB) (*PostgresStore, error) {
	return &PostgresStore{db: db}, nil
}

// Ping satisfies database.HealthChecker so /healthz can report on db state.
func (s *PostgresStore) Ping(ctx context.Context) error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

func (s *PostgresStore) List(ctx context.Context, tenantID string) ([]contracts.ServiceRecord, error) {
	var rows []serviceRow
	if err := s.db.WithContext(ctx).
		Where("tenant_id = ?", tenantID).
		Order("service_id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]contracts.ServiceRecord, 0, len(rows))
	for _, r := range rows {
		rec, err := rowToRecord(r)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

func (s *PostgresStore) Get(ctx context.Context, tenantID, serviceID string) (*contracts.ServiceRecord, error) {
	var r serviceRow
	err := s.db.WithContext(ctx).
		Where("tenant_id = ? AND service_id = ?", tenantID, serviceID).
		First(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rec, err := rowToRecord(r)
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *PostgresStore) Upsert(ctx context.Context, record contracts.ServiceRecord) error {
	manifestJSON, err := json.Marshal(record.Manifest)
	if err != nil {
		return err
	}
	row := serviceRow{
		TenantID:    record.TenantID,
		ServiceID:   record.Manifest.ID,
		Manifest:    manifestJSON,
		Stage:       string(record.Stage),
		Enabled:     record.Enabled,
		InstalledAt: record.InstalledAt,
		UpdatedAt:   record.UpdatedAt,
		LastError:   record.LastError,
	}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "tenant_id"}, {Name: "service_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"manifest", "stage", "enabled", "updated_at", "last_error",
		}),
	}).Create(&row).Error
}

func (s *PostgresStore) Delete(ctx context.Context, tenantID, serviceID string) error {
	res := s.db.WithContext(ctx).
		Where("tenant_id = ? AND service_id = ?", tenantID, serviceID).
		Delete(&serviceRow{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func rowToRecord(r serviceRow) (contracts.ServiceRecord, error) {
	var m contracts.ServiceManifest
	if err := json.Unmarshal(r.Manifest, &m); err != nil {
		return contracts.ServiceRecord{}, err
	}
	return contracts.ServiceRecord{
		Manifest:    m,
		Stage:       contracts.ServiceStage(r.Stage),
		Enabled:     r.Enabled,
		InstalledAt: r.InstalledAt,
		UpdatedAt:   r.UpdatedAt,
		LastError:   r.LastError,
		TenantID:    r.TenantID,
	}, nil
}
