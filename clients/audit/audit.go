// Package audit is the client for the platform's built-in audit service.
//
//	auditing := audit.New(platform)
//	err := auditing.Record(ctx, "item.delete", itemID, "success", nil)
//
// The gRPC dial happens behind the scenes — the platform catalog resolves the
// service's address, so nothing here hardcodes a host.
package audit

import (
	"context"

	"github.com/neokarl/sdk-go/client"
	auditv1 "platform/clients/audit/v1"
)

const serviceID = "audit"

// Entry is one audit log entry.
type Entry = auditv1.Entry

// Client calls the platform's audit service.
type Client struct{ platform *client.Client }

// New builds an audit-service client over a connected platform client.
func New(platform *client.Client) *Client { return &Client{platform: platform} }

// service resolves a connection to the audit service. Connections are pooled by
// the platform client, so this is cheap per call.
func (c *Client) service() (auditv1.AuditServiceClient, error) {
	conn, err := c.platform.Conn(serviceID)
	if err != nil {
		return nil, err
	}
	return auditv1.NewAuditServiceClient(conn), nil
}

// Record writes an audit entry. The actor, tenant and request id come from the
// propagated call identity rather than being passed here — an audit trail a
// caller can label itself in is not an audit trail.
func (c *Client) Record(ctx context.Context, action, target, outcome string, meta map[string]string) error {
	svc, err := c.service()
	if err != nil {
		return err
	}
	_, err = svc.Record(ctx, &auditv1.RecordRequest{
		Action:  action,
		Target:  target,
		Outcome: outcome,
		Meta:    meta,
	})
	return err
}

// List returns up to limit recent audit entries for the calling tenant.
func (c *Client) List(ctx context.Context, limit int) ([]*Entry, error) {
	svc, err := c.service()
	if err != nil {
		return nil, err
	}
	resp, err := svc.List(ctx, &auditv1.ListRequest{Limit: int32(limit)})
	if err != nil {
		return nil, err
	}
	return resp.GetEntries(), nil
}
