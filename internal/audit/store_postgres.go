// store_postgres.go — durable audit sink. Replaces the in-memory ring for
// production: every Record persists to the audit_logs table. Schema is owned
// by the SQL migrations under migrations/; this sink assumes the table exists.
package audit

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"
)

type auditRow struct {
	ID        string         `gorm:"primaryKey;column:id"`
	Timestamp time.Time      `gorm:"not null;index;column:timestamp"`
	Actor     string         `gorm:"not null;column:actor"`
	TenantID  string         `gorm:"index;column:tenant_id"`
	Action    string         `gorm:"not null;index;column:action"`
	Target    string         `gorm:"column:target"`
	Outcome   string         `gorm:"column:outcome"`
	RequestID string         `gorm:"column:request_id"`
	Meta      map[string]any `gorm:"serializer:json;type:jsonb;column:meta"`
}

func (auditRow) TableName() string { return "audit_logs" }

// PostgresLogger persists audit entries to Postgres.
type PostgresLogger struct {
	db  *gorm.DB
	log *slog.Logger
}

// NewPostgresLogger builds a durable logger. The audit_logs table must
// already exist (created by the SQL migrations).
func NewPostgresLogger(db *gorm.DB, log *slog.Logger) (*PostgresLogger, error) {
	if log == nil {
		log = slog.Default()
	}
	return &PostgresLogger{db: db, log: log}, nil
}

// New builds the durable audit logger as the Logger interface. The composition
// root depends on the interface, not the concrete sink — construction of the
// sink is the audit package's own responsibility.
func New(db *gorm.DB, log *slog.Logger) (Logger, error) {
	return NewPostgresLogger(db, log)
}

// Record persists one entry. The Logger contract has no error return — a write
// failure must never break the audited action — so failures are logged.
func (l *PostgresLogger) Record(ctx context.Context, action, target, outcome string, meta map[string]any) {
	e := newEntry(ctx, action, target, outcome, meta)
	row := auditRow{
		ID: e.ID, Timestamp: e.Timestamp, Actor: e.Actor, TenantID: e.TenantID,
		Action: e.Action, Target: e.Target, Outcome: e.Outcome, RequestID: e.RequestID, Meta: e.Meta,
	}
	if err := l.db.WithContext(ctx).Create(&row).Error; err != nil {
		l.log.LogAttrs(ctx, slog.LevelError, "audit.persist",
			slog.String("error", err.Error()), slog.String("action", action))
	}
}

// List returns the most recent entries, newest first.
func (l *PostgresLogger) List(ctx context.Context, limit int) []Entry {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	var rows []auditRow
	if err := l.db.WithContext(ctx).Order("timestamp DESC").Limit(limit).Find(&rows).Error; err != nil {
		l.log.LogAttrs(ctx, slog.LevelError, "audit.list", slog.String("error", err.Error()))
		return nil
	}
	out := make([]Entry, 0, len(rows))
	for _, r := range rows {
		out = append(out, Entry{
			ID: r.ID, Timestamp: r.Timestamp, Actor: r.Actor, TenantID: r.TenantID,
			Action: r.Action, Target: r.Target, Outcome: r.Outcome, RequestID: r.RequestID, Meta: r.Meta,
		})
	}
	return out
}
