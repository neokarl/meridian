// Package app is the platform's composition root. It owns the dependency graph
// between services — which service depends on which — and their construction
// order, so cmd/api stays a thin boot sequence. Each service knows how to build
// itself (its New); app only decides how they fit together and exposes the
// transport surfaces (HTTP, gRPC) and lifecycle (Build, Seed, Close).
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	sdkauth "github.com/neokarl/sdk-go/auth"
	"github.com/neokarl/sdk-go/events"
	"platform/internal/audit"
	"platform/internal/auth"
	"platform/internal/auth/bff"
	"platform/internal/auth/session"
	"platform/internal/config"
	"platform/internal/keycloak"
	"platform/internal/navigation"
	"platform/internal/permissions"
	"platform/internal/registry"
	"platform/internal/tenants"
	"platform/internal/users"
	"platform/migrations"
)

// Container holds the live services constructed at boot. The transport layers
// (http.go, grpc.go) and seeding (seed.go) read from it; nothing else mutates
// it after Build returns.
type Container struct {
	cfg config.Config

	audit    audit.Logger
	events   events.Bus
	registry *registry.Service
	nav      *navigation.Service
	users    *users.Service
	tenants  *tenants.Service
	sessions *session.Service
	verifier auth.Verifier
	// authVerifier is the framework JWKS verifier, set only when OIDC_ISSUER is
	// configured. Non-nil enables gRPC service-plane token verification.
	authVerifier *sdkauth.Verifier
	// bff is the backend-for-frontend edge (OIDC login + GraphQL proxy), set
	// only when OIDC + a BFF client secret are configured.
	bff *bff.Edge
	// authzAdmin is the Keycloak Admin client (service account) — the write side
	// of the PDP: provisions services' authz on install and backs the admin
	// pages. Set only when OIDC is configured.
	authzAdmin *keycloak.Admin

	closers []func() error
}

// Build opens the database, then bootstraps each service by looping over the
// ordered service list. That order IS the dependency graph — steps run top to
// bottom, so a bootstrap may read services built by earlier ones (registry
// needs audit + events, navigation derives from registry, the auth verifier
// needs sessions + users).
//
// On a partial failure it returns the Container built so far so the caller can
// Close() whatever resources were already opened.
func Build(cfg config.Config, log *slog.Logger) (*Container, error) {
	c := &Container{cfg: cfg}

	db, err := openDB(cfg)
	if err != nil {
		return c, err
	}

	// Apply schema migrations before any service boots — the bootsteps below
	// read/write these tables (e.g. tenants.EnsureDefault seeds the default
	// tenant). Idempotent (tracked in schema_migrations), so this is safe on
	// every start; it means a fresh database (e.g. after `docker compose down
	// -v`) comes up ready without a separate `cmd/migrate` step. `cmd/migrate`
	// stays for explicit/CI use. (Single-instance assumption; gate this if you
	// run multiple replicas against one database.)
	if err := migrations.Apply(context.Background(), db, log); err != nil {
		return c, fmt.Errorf("migrations: %w", err)
	}

	for _, svc := range c.services() {
		if err := svc.bootstrap(c, db, log); err != nil {
			return c, fmt.Errorf("%s: %w", svc.name, err)
		}
	}

	return c, nil
}

// service is one entry in the boot sequence: a named bootstrap that constructs
// a service (via its own New) and stores it on the Container.
type bootStep struct {
	name      string
	bootstrap func(c *Container, db *gorm.DB, log *slog.Logger) error
}

// services is the ordered boot sequence. Order matters — it encodes the
// dependency graph, since each bootstrap may read services built above it. To
// add a service, insert an entry at the right position; Build needs no change.
func (c *Container) services() []bootStep {
	return []bootStep{
		{"audit", func(c *Container, db *gorm.DB, log *slog.Logger) (err error) {
			c.audit, err = audit.New(db, log)
			return err
		}},
		{"events", func(c *Container, db *gorm.DB, log *slog.Logger) (err error) {
			// Durable Redis Streams bus when REDIS_ADDR is set; in-process
			// fallback (non-durable) for solo dev.
			c.events, err = events.New(events.Config{RedisAddr: c.cfg.RedisAddr})
			if err != nil {
				return err
			}
			c.closers = append(c.closers, c.events.Close)
			mode := "in-process"
			if c.cfg.RedisAddr != "" {
				mode = "redis-streams"
			}
			log.Info("events", "backend", mode)
			return nil
		}},
		{"registry", func(c *Container, db *gorm.DB, log *slog.Logger) (err error) {
			// When an IdP is configured, the Keycloak Admin client is the PDP's
			// write side: it provisions each service's authz on install.
			var prov registry.AuthzProvisioner
			if c.cfg.OIDCIssuer != "" {
				c.authzAdmin = keycloak.New(c.cfg.OIDCIssuer, c.cfg.AuthzClient, c.cfg.AuthzClientSecret)
				prov = permissions.NewProvisioner(c.authzAdmin)
			}
			c.registry, err = registry.New(db, c.audit, c.events, c.cfg.Version, builtinServices(c.cfg.GRPCAdvertise), prov)
			return err
		}},
		{"navigation", func(c *Container, db *gorm.DB, log *slog.Logger) error {
			c.nav = navigation.NewService(c.registry)
			return nil
		}},
		{"users", func(c *Container, db *gorm.DB, log *slog.Logger) (err error) {
			c.users, err = users.New(db)
			return err
		}},
		{"tenants", func(c *Container, db *gorm.DB, log *slog.Logger) (err error) {
			if c.tenants, err = tenants.New(db); err != nil {
				return err
			}
			// Best-effort (matches prior behavior): a default-tenant failure
			// must not abort boot.
			_ = c.tenants.EnsureDefault(context.Background(), c.cfg.DefaultTenant)
			return nil
		}},
		{"sessions", func(c *Container, db *gorm.DB, log *slog.Logger) (err error) {
			c.sessions, err = session.New(db)
			return err
		}},
		{"auth", func(c *Container, db *gorm.DB, log *slog.Logger) error {
			// The browser edge always authenticates by opaque platform session:
			// the BFF login sets it as an httpOnly cookie (Keycloak abstracted
			// behind it), and SessionVerifier resolves session → local user. This
			// is the only identity the browser holds — it never sees a JWT.
			c.verifier = auth.NewSessionVerifier(c.sessions, c.users)

			// When OIDC is configured, additionally build the JWKS verifier for
			// the *service plane* — gRPC peers, the GraphQL subgraph, and the
			// Postgres TokenValidator all verify real issuer-signed JWTs with it.
			// The browser never uses it.
			if c.cfg.OIDCIssuer != "" {
				// Which audience mode we run in is a deliberate choice, not a
				// consequence of an unset variable. Say so here rather than
				// letting the SDK's error surface wrapped in "oidc verifier:".
				if c.cfg.OIDCAudience == "" && !c.cfg.OIDCSkipAudienceCheck {
					return fmt.Errorf("OIDC_ISSUER is set but OIDC_AUDIENCE is empty: set it to " +
						"this service's expected token audience, or set OIDC_SKIP_AUDIENCE_CHECK=true " +
						"to accept any audience from this issuer")
				}
				av, err := sdkauth.New(context.Background(), sdkauth.Config{
					IssuerURL:         c.cfg.OIDCIssuer,
					Audience:          c.cfg.OIDCAudience,
					SkipAudienceCheck: c.cfg.OIDCSkipAudienceCheck,
				})
				if err != nil {
					return fmt.Errorf("oidc verifier: %w", err)
				}
				c.authVerifier = av
				audience := c.cfg.OIDCAudience
				if c.cfg.OIDCSkipAudienceCheck {
					audience = "unchecked"
				}
				log.Info("auth", "edge", "session", "service-plane", "oidc",
					"issuer", c.cfg.OIDCIssuer, "audience", audience)
				return nil
			}
			log.Info("auth", "edge", "session", "service-plane", "none")
			return nil
		}},
		{"bff", func(c *Container, db *gorm.DB, log *slog.Logger) error {
			// The backend-for-frontend edge needs a real IdP + a confidential
			// client. Absent either, the platform runs without browser login
			// (dev / API-only).
			if c.cfg.OIDCIssuer == "" || c.cfg.BFFClientSecret == "" {
				return nil
			}
			// The PDP (Keycloak Authorization Services) resolves the user's
			// entitlement snapshot at login; the resource-server client owns the
			// authz model.
			pdp := permissions.NewKeycloakPDP(c.cfg.OIDCIssuer, c.cfg.AuthzClient)
			h, err := bff.New(context.Background(), bff.Config{
				IssuerURL:    c.cfg.OIDCIssuer,
				ClientID:     c.cfg.BFFClientID,
				ClientSecret: c.cfg.BFFClientSecret,
				RedirectURL:  c.cfg.BFFRedirectURL,
				RouterURL:    c.cfg.RouterURL,
				AppRedirect:  c.cfg.AppRedirect,
			}, c.sessions, c.users, pdp)
			if err != nil {
				return fmt.Errorf("bff: %w", err)
			}
			c.bff = h
			log.Info("bff", "mode", "enabled", "router", c.cfg.RouterURL)
			return nil
		}},
	}
}

// Close releases any adapter that owns external resources. Safe to call even
// when Build returned an error partway through — only successfully-opened
// resources are registered as closers.
func (c *Container) Close() {
	for _, cl := range c.closers {
		_ = cl()
	}
}

func openDB(cfg config.Config) (*gorm.DB, error) {
	if cfg.PostgresDSN == "" {
		return nil, errors.New("POSTGRES_DSN is required")
	}
	db, err := gorm.Open(postgres.Open(cfg.PostgresDSN), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	return db, nil
}

// logErr logs an operation failure at error level — the single definition of
// the platform's "op + error" log shape, shared by the wiring and seed paths.
func logErr(log *slog.Logger, op string, err error) {
	log.LogAttrs(context.Background(), slog.LevelError, op,
		slog.String("error", err.Error()))
}
