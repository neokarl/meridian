// grpc.go — the gRPC server adapter for the tenant service. Delegates to the
// transport-agnostic domain Service so gRPC and REST share the same logic.
package tenants

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tenantv1 "platform/clients/tenant/v1"
)

// TenantServer adapts Service to the gRPC TenantService.
type TenantServer struct {
	tenantv1.UnimplementedTenantServiceServer
	svc *Service
}

func NewTenantServer(svc *Service) *TenantServer { return &TenantServer{svc: svc} }

func (s *TenantServer) GetTenant(ctx context.Context, req *tenantv1.GetTenantRequest) (*tenantv1.GetTenantResponse, error) {
	t, err := s.svc.GetByID(ctx, req.GetId())
	if err != nil {
		return nil, tenantErr(err, req.GetId())
	}
	return &tenantv1.GetTenantResponse{Tenant: toProtoTenant(t)}, nil
}

func (s *TenantServer) GetTenantBySlug(ctx context.Context, req *tenantv1.GetTenantBySlugRequest) (*tenantv1.GetTenantResponse, error) {
	t, err := s.svc.GetBySlug(ctx, req.GetSlug())
	if err != nil {
		return nil, tenantErr(err, req.GetSlug())
	}
	return &tenantv1.GetTenantResponse{Tenant: toProtoTenant(t)}, nil
}

func (s *TenantServer) ListTenants(ctx context.Context, _ *tenantv1.ListTenantsRequest) (*tenantv1.ListTenantsResponse, error) {
	ts, err := s.svc.List(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out := make([]*tenantv1.Tenant, 0, len(ts))
	for i := range ts {
		out = append(out, toProtoTenant(&ts[i]))
	}
	return &tenantv1.ListTenantsResponse{Tenants: out}, nil
}

func (s *TenantServer) CreateTenant(ctx context.Context, req *tenantv1.CreateTenantRequest) (*tenantv1.GetTenantResponse, error) {
	t, err := s.svc.Create(ctx, CreateInput{Name: req.GetName(), Slug: req.GetSlug()})
	if err != nil {
		return nil, tenantErr(err, req.GetName())
	}
	return &tenantv1.GetTenantResponse{Tenant: toProtoTenant(t)}, nil
}

func tenantErr(err error, key string) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return status.Errorf(codes.NotFound, "tenant %q not found", key)
	case errors.Is(err, ErrSlugTaken):
		return status.Errorf(codes.AlreadyExists, "tenant slug %q in use", key)
	case errors.Is(err, ErrInvalid):
		return status.Error(codes.InvalidArgument, "invalid tenant input")
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func toProtoTenant(t *Tenant) *tenantv1.Tenant {
	return &tenantv1.Tenant{Id: t.ID, Name: t.Name, Slug: t.Slug, Status: t.Status}
}
