// grpc.go — the platform's gRPC server, exposing the built-in services
// (user / tenant / audit) for service-to-service calls. Browsers use the
// HTTP/REST surface (http.go); gRPC is backend-only. Each service package owns
// its own gRPC adapter (e.g. users.NewUserServer).
package app

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"

	sdkauth "github.com/neokarl/sdk-go/auth"
	mw "github.com/neokarl/sdk-go/middleware"
	"github.com/neokarl/sdk-go/service"
	"github.com/neokarl/sdk-go/transport"
	auditv1 "platform/clients/audit/v1"
	authv1 "platform/clients/auth/v1"
	tenantv1 "platform/clients/tenant/v1"
	userv1 "platform/clients/user/v1"
	"platform/internal/audit"
	"platform/internal/auth/validator"
	"platform/internal/tenants"
	"platform/internal/users"
)

// StartGRPC builds and starts the platform gRPC server exposing the built-in
// services, returning a graceful-stop function. Binding failures are returned
// synchronously.
func (c *Container) StartGRPC(log *slog.Logger) (func(), error) {
	// When OIDC is configured, verify every service-plane call's bearer token
	// against the issuer's JWKS before it reaches a handler — the trusted
	// identity comes from the signed token, not from wire metadata. In dev
	// (no OIDC) the interceptor is omitted and identityBridge falls back to the
	// propagated (unverified) identity.
	interceptors := []grpc.UnaryServerInterceptor{}
	if c.authVerifier != nil {
		interceptors = append(interceptors, c.authVerifier.GRPCUnary())
	}
	interceptors = append(interceptors, identityBridge)

	opts := []service.GRPCOption{
		service.WithGRPCLogger(log),
		service.WithGRPCInterceptors(interceptors...),
	}
	// Mutual TLS on the service plane when certs are configured: the channel is
	// encrypted and the caller's client certificate is verified. In dev without
	// certs, gRPC stays plaintext so `go run` needs no setup.
	if c.cfg.GRPCTLSCA != "" && c.cfg.GRPCTLSCert != "" && c.cfg.GRPCTLSKey != "" {
		opts = append(opts, service.WithMTLS(c.cfg.GRPCTLSCA, c.cfg.GRPCTLSCert, c.cfg.GRPCTLSKey))
		log.Info("grpc.tls", "mode", "mutual")
	}
	srv, err := service.NewGRPCServer(opts...)
	if err != nil {
		return nil, err
	}

	srv.Register(func(s *grpc.Server) {
		userv1.RegisterUserServiceServer(s, users.NewUserServer(c.users))
		tenantv1.RegisterTenantServiceServer(s, tenants.NewTenantServer(c.tenants))
		auditv1.RegisterAuditServiceServer(s, audit.NewAuditServer(c.audit))
		// The token validator (called by the Postgres OAuth validator module)
		// needs the JWKS verifier, so it is only served when OIDC is configured.
		if c.authVerifier != nil {
			authv1.RegisterTokenValidatorServer(s, validator.New(c.authVerifier))
		}
	})
	srv.SetServing(userv1.UserService_ServiceDesc.ServiceName, true)
	srv.SetServing(tenantv1.TenantService_ServiceDesc.ServiceName, true)
	srv.SetServing(auditv1.AuditService_ServiceDesc.ServiceName, true)
	if c.authVerifier != nil {
		srv.SetServing(authv1.TokenValidator_ServiceDesc.ServiceName, true)
	}

	if err := srv.Start(c.cfg.GRPCBindAddr); err != nil {
		return nil, err
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Close(ctx)
	}, nil
}

// identityBridge maps the call identity onto the platform's middleware context
// keys, so built-in handlers and the audit logger attribute calls to the
// originating principal. It prefers the *verified* identity from the auth
// interceptor (a signed token's claims); when OIDC is off it falls back to the
// propagated transport identity (dev only, unverified). RequestID is pure
// correlation and always taken from the transport envelope.
func identityBridge(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if id, ok := sdkauth.IdentityFrom(ctx); ok {
		// Verified principal — user subject or service account.
		if id.Subject != "" {
			ctx = mw.WithUserID(ctx, id.Subject)
		}
		if id.TenantID != "" {
			ctx = mw.WithTenantID(ctx, id.TenantID)
		}
	} else if id, ok := transport.IdentityFrom(ctx); ok {
		if id.UserID != "" {
			ctx = mw.WithUserID(ctx, id.UserID)
		}
		if id.TenantID != "" {
			ctx = mw.WithTenantID(ctx, id.TenantID)
		}
	}
	if id, ok := transport.IdentityFrom(ctx); ok && id.RequestID != "" {
		ctx = mw.WithRequestID(ctx, id.RequestID)
	}
	return handler(ctx, req)
}
