// Package tenant is the client for the platform's built-in tenant service.
//
//	tenants := tenant.New(platform)
//	t, err := tenants.GetBySlug(ctx, "acme")
//
// The gRPC dial happens behind the scenes — the platform catalog resolves the
// service's address, so nothing here hardcodes a host.
package tenant

import (
	"context"

	"github.com/neokarl/sdk-go/client"
	tenantv1 "platform/clients/tenant/v1"
)

const serviceID = "tenant"

// Tenant is a tenant record.
type Tenant = tenantv1.Tenant

// Client calls the platform's tenant service.
type Client struct{ platform *client.Client }

// New builds a tenant-service client over a connected platform client.
func New(platform *client.Client) *Client { return &Client{platform: platform} }

// service resolves a connection to the tenant service. Connections are pooled
// by the platform client, so this is cheap per call.
func (c *Client) service() (tenantv1.TenantServiceClient, error) {
	conn, err := c.platform.Conn(serviceID)
	if err != nil {
		return nil, err
	}
	return tenantv1.NewTenantServiceClient(conn), nil
}

// Get looks up a tenant by id.
func (c *Client) Get(ctx context.Context, id string) (*Tenant, error) {
	svc, err := c.service()
	if err != nil {
		return nil, err
	}
	resp, err := svc.GetTenant(ctx, &tenantv1.GetTenantRequest{Id: id})
	if err != nil {
		return nil, err
	}
	return resp.GetTenant(), nil
}

// GetBySlug looks up a tenant by slug.
func (c *Client) GetBySlug(ctx context.Context, slug string) (*Tenant, error) {
	svc, err := c.service()
	if err != nil {
		return nil, err
	}
	resp, err := svc.GetTenantBySlug(ctx, &tenantv1.GetTenantBySlugRequest{Slug: slug})
	if err != nil {
		return nil, err
	}
	return resp.GetTenant(), nil
}

// List returns all tenants the caller may see.
func (c *Client) List(ctx context.Context) ([]*Tenant, error) {
	svc, err := c.service()
	if err != nil {
		return nil, err
	}
	resp, err := svc.ListTenants(ctx, &tenantv1.ListTenantsRequest{})
	if err != nil {
		return nil, err
	}
	return resp.GetTenants(), nil
}

// Create makes a tenant.
func (c *Client) Create(ctx context.Context, name, slug string) (*Tenant, error) {
	svc, err := c.service()
	if err != nil {
		return nil, err
	}
	resp, err := svc.CreateTenant(ctx, &tenantv1.CreateTenantRequest{Name: name, Slug: slug})
	if err != nil {
		return nil, err
	}
	return resp.GetTenant(), nil
}
