// seed.go — first-boot seeding for the default admin user, plus the built-in
// service manifest list. The built-ins are NOT persisted: they're handed to the
// registry (registry.New) and merged into the discovery catalog at read time,
// so they're always present, never installable, and never shown on the admin
// Services page. See registry.ListEnabled.
package app

import (
	"context"
	"log/slog"
	"os"

	"github.com/neokarl/sdk-go/contracts"
	auditv1 "platform/clients/audit/v1"
	tenantv1 "platform/clients/tenant/v1"
	userv1 "platform/clients/user/v1"
	"platform/internal/permissions"
	"platform/internal/users"
)

// Seed runs first-boot seeding: the default admin user. Built-in services are
// not seeded (they live in-memory via the registry, see builtinServices);
// external services are registered explicitly via the Services page.
func (c *Container) Seed(log *slog.Logger) {
	c.seedPlatformAuthz(log)
	c.seedDefaultAdmin(log)
}

// seedPlatformAuthz provisions the platform's OWN authz model into the PDP —
// resource "platform", scope "platform.admin", role platform-admin, and the
// grant permission — using the same provisioner services use on install. Doing
// it at boot (idempotently) makes the model self-healing: it survives Keycloak
// re-imports (start-dev is ephemeral) without depending on the realm's
// authorizationSettings importing correctly. No-op when no IdP is configured.
func (c *Container) seedPlatformAuthz(log *slog.Logger) {
	if c.authzAdmin == nil {
		return
	}
	az := &contracts.ServiceAuthz{
		Scopes: []string{"platform.admin"},
		Roles: []contracts.AuthzRole{
			{Name: "platform-admin", Description: "Full platform administrator", Grants: []string{"platform.admin"}},
		},
	}
	if err := permissions.NewProvisioner(c.authzAdmin).ProvisionAuthz(context.Background(), "platform", az); err != nil {
		logErr(log, "authz.seed.platform", err)
		return
	}
	log.LogAttrs(context.Background(), slog.LevelInfo, "authz.seed.platform",
		slog.String("resource", "platform"), slog.String("scope", "platform.admin"))
}

// builtinServices is the platform's own always-present services (user / tenant /
// audit). They run in-process in the platform host and expose no frontend remote
// (Type=api, no entry) — only a gRPC address peers discover. Handed to
// registry.New; merged into the discovery catalog, never persisted.
func builtinServices(grpcAdvertise string) []contracts.ServiceManifest {
	return []contracts.ServiceManifest{
		{
			ID:              "user",
			Name:            "User Service",
			Version:         "1.0.0",
			Type:            contracts.ServiceTypeAPI,
			PlatformVersion: "^1.0.0",
			Description:     "Built-in user directory, exposed over gRPC.",
			GRPCAddress:     grpcAdvertise,
			GRPCServices:    []string{userv1.UserService_ServiceDesc.ServiceName},
		},
		{
			ID:              "tenant",
			Name:            "Tenant Service",
			Version:         "1.0.0",
			Type:            contracts.ServiceTypeAPI,
			PlatformVersion: "^1.0.0",
			Description:     "Built-in tenant directory + admin, exposed over gRPC.",
			GRPCAddress:     grpcAdvertise,
			GRPCServices:    []string{tenantv1.TenantService_ServiceDesc.ServiceName},
		},
		{
			ID:              "audit",
			Name:            "Audit Service",
			Version:         "1.0.0",
			Type:            contracts.ServiceTypeAPI,
			PlatformVersion: "^1.0.0",
			Description:     "Built-in operator audit log, exposed over gRPC.",
			GRPCAddress:     grpcAdvertise,
			GRPCServices:    []string{auditv1.AuditService_ServiceDesc.ServiceName},
		},
	}
}

// seedDefaultAdmin ensures a usable login exists on first boot. Reads
// credentials from PLATFORM_ADMIN_USERNAME / PLATFORM_ADMIN_PASSWORD env vars
// (defaults: admin / admin). Idempotent — skips if the user already exists.
func (c *Container) seedDefaultAdmin(log *slog.Logger) {
	username := envOrDefault("PLATFORM_ADMIN_USERNAME", "admin")
	password := envOrDefault("PLATFORM_ADMIN_PASSWORD", "admin")

	if _, err := c.users.GetByUsername(context.Background(), username); err == nil {
		return // already seeded
	}

	_, err := c.users.Create(context.Background(), users.CreateInput{
		Username:    username,
		Password:    password,
		DisplayName: "Platform Admin",
		Email:       "admin@example.com",
		Roles:       []string{"admin"},
		Permissions: []string{
			"hello.read",
			"sink.read", "sink.write",
			"reports.read", "reports.export",
			"platform.admin",
		},
		TenantID: c.cfg.DefaultTenant,
	})
	if err != nil {
		logErr(log, "users.seed.admin", err)
		return
	}
	log.LogAttrs(context.Background(), slog.LevelInfo, "users.seed.admin",
		slog.String("username", username))
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
