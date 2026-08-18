// consumers.go — wiring the platform's event consumers. Each runs as a durable
// consumer group over the Redis Streams bus (group = "platform"), so events
// published by any service are delivered at-least-once, survive a consumer
// restart (replay), and are redelivered if a handler fails.
//
// The handlers themselves live with the concern they serve. This file decides
// which events reach which handler, and nothing else — a composition root that
// implements behaviour stops being a composition root.
package app

import (
	"context"
	"log/slog"

	"github.com/neokarl/sdk-go/events"

	"platform/internal/audit"
)

// StartConsumers launches the platform's event consumers in the background and
// returns a stop function that drains them on shutdown.
func (c *Container) StartConsumers(log *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())

	c.consume(ctx, log, "platform", []string{"engagement.created"}, audit.Observe(c.audit, log))

	log.Info("consumers.started", "group", "platform")
	return cancel
}

// consume runs one consumer group in a goroutine, logging if it exits for a
// reason other than shutdown.
func (c *Container) consume(ctx context.Context, log *slog.Logger, group string, names []string, h events.Handler) {
	go func() {
		if err := c.events.Consume(ctx, group, names, h); err != nil && ctx.Err() == nil {
			log.Error("consumer.stopped", "group", group, "events", names, "err", err)
		}
	}()
}
