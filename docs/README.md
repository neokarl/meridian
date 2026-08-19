# Platform Backend

Go + Echo implementation of the platform per [BACKEND.md](../../BACKEND.md).

## Quickstart

```bash
cd backend
go run ./cmd/api      # boots on :8080 with in-memory stores, no external deps
```

The frontend shell (`../../platform/frontend`, its own repo) reads the manifest registry from
`http://localhost:8080/api/v1/plugins/manifests` by default.

## Endpoints

| Method | Path                              | Purpose                                       |
| ------ | --------------------------------- | --------------------------------------------- |
| GET    | `/healthz`                        | Liveness                                      |
| GET    | `/readyz`                         | Readiness (checks pubsub, etc.)               |
| GET    | `/api/v1/plugins`                 | Full `PluginRecord` list (lifecycle + manifest) |
| GET    | `/api/v1/plugins/manifests`       | Enabled manifests — shape the shell consumes  |
| POST   | `/api/v1/plugins`                 | Install a plugin manifest                     |
| GET    | `/api/v1/plugins/:id`             | Get one record                                |
| PATCH  | `/api/v1/plugins/:id`             | Enable / disable                              |
| DELETE | `/api/v1/plugins/:id`             | Uninstall                                     |
| GET    | `/api/v1/navigation`              | Aggregated nav from enabled plugins           |
| GET    | `/api/v1/audit?limit=N`           | Recent audit entries                          |

## Headers

| Header           | Purpose                                                      |
| ---------------- | ------------------------------------------------------------ |
| `X-Request-ID`   | Echoed (or minted) — used for log correlation                |
| `X-Tenant-ID`    | Selects tenant scope (default: `default`)                    |
| `Authorization`  | `Bearer <token>` — verified by OIDC (when configured)        |
| `X-Dev-User`     | Dev-only identity (format `id|displayName|perm1,perm2`)      |

## Configuration

Environment variables (see [`internal/config/config.go`](../internal/config/config.go)):

- `PLATFORM_ENV` — `dev` / `staging` / `prod`
- `PLATFORM_VERSION` — semver, validated against plugin manifests
- `PLATFORM_BIND` — `:8080`
- `POSTGRES_DSN` — when set, the (TODO) GORM store activates
- `REDIS_ADDR` — when set, the (TODO) Redis pub/sub activates
- `OIDC_ISSUER` — when set, the (TODO) OIDC verifier activates
- `CORS_ORIGINS` — comma-separated; defaults to `http://localhost:3000`
- `DEFAULT_TENANT` — fallback when no `X-Tenant-ID` header
- `SEED_DEV_PLUGINS` — bootstrap the demo plugin set on first boot

## What ships today vs what's stubbed

| Package                             | Status                                                     |
| ----------------------------------- | ---------------------------------------------------------- |
| `internal/registry`                 | **Live** — full CRUD + validation + lifecycle              |
| `internal/audit`                    | **Live** — Postgres sink + `/api/v1/audit`                 |
| `internal/navigation`               | **Live** — derived from manifests                          |
| `internal/health`                   | **Live** — `/healthz` + `/readyz`                          |
| `internal/auth`                     | **Live** — boundary; `session/`, `bff/`, `validator/`      |
| `internal/permissions`              | **Live** — PDP seam over `internal/keycloak`               |
| `internal/keycloak`                 | **Live** — Admin + Authorization Services client           |
| `internal/gateway`                  | **Live** — reverse proxy, injects the session bearer       |
| `internal/graphql`                  | **Live** — Apollo Federation subgraph (mostly generated)   |
| `internal/framework`                | **Live** — serves + enforces the generated contract        |
| `internal/tenants` / `users`        | **Live** — gRPC + Postgres store                           |
| `internal/authz` / `store`          | Shared helpers — admin PEP, unique-violation detection     |

Events, logging and tracing are not packages here: they come from the SDK
(`github.com/neokarl/sdk-go/events`, `.../observability`). `internal/database`,
`internal/redis`, `internal/oidc`, `internal/jobs` and `internal/telemetry`
appeared in earlier versions of this table and never existed, or were empty
shells that have since been deleted.

## Layout

```
services/meridian/                  # Go module root (module: platform)
├── cmd/{api,worker,scheduler,migrate,docspreview}/  # runtime entrypoints
├── tools/{certgen,schemagen}/      # build-time tools, not shipped
├── internal/                       # everything private to the module
│   ├── app/                        # composition root: wires services, HTTP, gRPC
│   ├── audit/ navigation/ permissions/ registry/  # domain services
│   ├── tenants/ users/             # …each self-constructs via New()
│   │   └── proto/v1/               # .proto source; generated Go goes to clients/
│   ├── auth/                       # the authentication boundary
│   │   ├── session/                #   opaque server-side sessions
│   │   ├── bff/                    #   OIDC login edge + GraphQL proxy
│   │   └── validator/              #   gRPC TokenValidator for Postgres OAuth
│   ├── keycloak/                   # infra adapter: Keycloak Admin + Authz APIs
│   ├── config/ gateway/ health/ graphql/ framework/  # plumbing
│   └── authz/ store/               # shared helpers
├── clients/{user,tenant,audit,auth}/  # PUBLIC contracts — own Go modules
├── migrations/                     # SQL migrations
├── buf.yaml  buf.gen.yaml          # proto workspace
├── scripts/                        # repo-local helpers
└── docs/                           # this file + future runbooks
```

Each gRPC service carries its own `proto/v1` source; the *generated* client is
emitted out of `internal/` into `clients/<svc>/`, its own Go module, because a
contract nobody outside this repo can import is not a contract. The composition
root (`internal/app`) owns the dependency graph so `cmd/api` stays a thin boot
sequence.
