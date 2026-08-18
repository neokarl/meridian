// consumer.go — recording domain events into the audit trail.

package audit

import (
	"context"
	"log/slog"

	"github.com/neokarl/sdk-go/events"
)

// Observe returns an event handler that writes an audit entry for every event it
// receives, so a cross-service event leaves a durable trace that it landed.
//
// Idempotent by construction: the entry carries the event id, and a redelivery
// records the same fact rather than a different one. That matters because
// delivery is at-least-once — a handler that could not tolerate seeing an event
// twice would be wrong on the bus's own terms.
func Observe(l Logger, log *slog.Logger) events.Handler {
	return func(ctx context.Context, e events.Event) error {
		log.LogAttrs(ctx, slog.LevelInfo, "event.received",
			slog.String("name", e.Name),
			slog.String("id", e.ID),
			slog.String("source", e.Source),
			slog.String("tenant", e.TenantID),
		)
		l.Record(ctx, e.Name+".observed", subjectOf(e), "ok",
			map[string]any{"eventId": e.ID, "source": e.Source})
		return nil
	}
}

// subjectOf picks the entity an event is about, for the audit entry's target.
// Events name their subject inconsistently across services, so this checks the
// conventional keys and falls back to the event id rather than recording an
// empty target.
func subjectOf(e events.Event) string {
	for _, key := range []string{"id", "engagementId", "serviceId", "userId", "tenantId"} {
		if v, ok := e.Payload[key].(string); ok && v != "" {
			return v
		}
	}
	return e.ID
}
