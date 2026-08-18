// grpc.go — the gRPC server adapter for the audit service, so any peer can
// record operator actions to the platform's tenant-scoped audit timeline. The
// actor/tenant/request-id are taken from the propagated call identity (bridged
// into the context), never the request body.
package audit

import (
	"context"
	"fmt"
	"time"

	auditv1 "platform/clients/audit/v1"
)

// AuditServer adapts the audit Logger to the gRPC AuditService.
type AuditServer struct {
	auditv1.UnimplementedAuditServiceServer
	logger Logger
}

func NewAuditServer(logger Logger) *AuditServer { return &AuditServer{logger: logger} }

func (s *AuditServer) Record(ctx context.Context, req *auditv1.RecordRequest) (*auditv1.RecordResponse, error) {
	outcome := req.GetOutcome()
	if outcome == "" {
		outcome = "ok"
	}
	s.logger.Record(ctx, req.GetAction(), req.GetTarget(), outcome, metaToAny(req.GetMeta()))
	return &auditv1.RecordResponse{}, nil
}

func (s *AuditServer) List(ctx context.Context, req *auditv1.ListRequest) (*auditv1.ListResponse, error) {
	entries := s.logger.List(ctx, int(req.GetLimit()))
	out := make([]*auditv1.Entry, 0, len(entries))
	for _, e := range entries {
		out = append(out, &auditv1.Entry{
			Id:        e.ID,
			Timestamp: e.Timestamp.Format(time.RFC3339),
			Actor:     e.Actor,
			TenantId:  e.TenantID,
			Action:    e.Action,
			Target:    e.Target,
			Outcome:   e.Outcome,
			RequestId: e.RequestID,
			Meta:      metaToString(e.Meta),
		})
	}
	return &auditv1.ListResponse{Entries: out}, nil
}

func metaToAny(m map[string]string) map[string]any {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func metaToString(m map[string]any) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = fmt.Sprint(v)
	}
	return out
}
