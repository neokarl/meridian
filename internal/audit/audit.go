// Package audit records security-relevant actions. Per BACKEND.md every
// service interaction must be audited.
//
// The sink is Postgres (store_postgres.go). The actor, tenant and request id are
// stamped from the call context rather than passed by the caller — an audit
// trail a caller can label itself in is not an audit trail.
package audit

import (
	"context"
	"time"

	"github.com/google/uuid"

	mw "github.com/neokarl/sdk-go/middleware"
)

// Entry is one audit event.
type Entry struct {
	ID        string         `json:"id"`
	Timestamp time.Time      `json:"timestamp"`
	Actor     string         `json:"actor"` // user id, or "platform" for shell-internal
	TenantID  string         `json:"tenantId"`
	Action    string         `json:"action"`  // dot-namespaced verb, e.g. "service.install"
	Target    string         `json:"target"`  // resource being acted on
	Outcome   string         `json:"outcome"` // "allow" | "deny" | "ok" | "error"
	RequestID string         `json:"requestId"`
	Meta      map[string]any `json:"meta,omitempty"`
}

// Logger is the surface app services depend on.
type Logger interface {
	Record(ctx context.Context, action, target, outcome string, meta map[string]any)
	List(ctx context.Context, limit int) []Entry
}

// newEntry builds an Entry, stamping actor/tenant/request id from context.
// Shared by every Logger implementation.
func newEntry(ctx context.Context, action, target, outcome string, meta map[string]any) Entry {
	entry := Entry{
		ID:        uuid.NewString(),
		Timestamp: time.Now().UTC(),
		Actor:     mw.UserIDFrom(ctx),
		TenantID:  mw.TenantIDFrom(ctx),
		Action:    action,
		Target:    target,
		Outcome:   outcome,
		RequestID: mw.RequestIDFrom(ctx),
		Meta:      meta,
	}
	if entry.Actor == "" {
		entry.Actor = "platform"
	}
	return entry
}
