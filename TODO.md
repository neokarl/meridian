# TODO

Outstanding work, roughly ordered by demo / architectural value. Pick top
item next session unless priorities shift.

## 1. Plugin enable/disable + remote install UI

The `PluginRegistry` already supports `setEnabled`; this just needs UI on the
Plugins page plus a "paste a manifest URL" flow that loads a plugin at runtime
without restarting the shell — the headline promise of the whole architecture.

- Add Enable/Disable toggle per plugin row on `PluginsPage`
- `Platform.activate` / `Platform.deactivate` already wired; just needs to react
  to `setEnabled`
- "Install plugin" dialog: paste an mf-manifest URL, fetch + validate, append
  to in-memory registry, activate
- Visual proof: live add a third plugin without rebuilding the shell

## 2. TanStack Query integration

Real plugins fetch from APIs, not in-process arrays. Wire a shared
`QueryClient` so plugins use `useQuery(...)` with dedupe / caching.

- Add `@platform/query` (or expose via SDK) with a single `QueryClientProvider`
  at App root
- Share `@tanstack/react-query` as MF singleton so each plugin uses the host's
  cache
- Convert one demo capability to a stub HTTP call so the value is visible

## 3. Audit logging + RBAC service

- New `AuditLog` service: every capability invoke recorded (caller, capability,
  user, allow/deny, timestamp)
- Viewer page (`/platform/audit`) — read-only, admin-only
- RBAC service centralises role → permission mapping (today roles are loose
  strings on `User`). Identity provider populates roles; RBAC resolves to
  permission set.

## 4. Plugin health monitoring

Per-plugin metrics + admin visibility.

- Platform records: load time, error count (from error boundaries), last error,
  capability invocation latency / error rate
- Emit `platform.plugin.metric` events for external observability
- New columns on PluginsPage; small sparkline per plugin

## 5. Real Module Federation HMR

Replace `vite build --watch` + manual browser refresh with proper MF dev mode.

- Investigate `@module-federation/vite` dev-mode plugin (or runtime HMR)
- Goal: edit plugin code → shell hot-reloads only that plugin's bundle
- Falls back gracefully if MF dev mode breaks

## 6. CSP policies + manifest validation

Defense in depth.

- Strict Content-Security-Policy headers on shell
- JSON-schema validation for `PluginManifest` before activation (backend now
  schema-validates at register via `manifest.schema.json` — B0; the frontend
  shell should validate against the same served schema before activation)
- Surface validation errors in PluginsPage

## 7. `@platform/shared` package

CLAUDE.md repo layout includes `packages/shared/` — currently absent (`packages/`
now holds only `typescript/`). Create once there's something to put in it
(formatters, schema helpers, common http/error utilities).

---

# Backend (Go) — outstanding

The backend skeleton runs end-to-end with in-memory stores and a dev OIDC
verifier. The seams for production adapters exist; the implementations are
the next work.

## B1. Postgres store (GORM) for plugins + audit

- `internal/database`: add GORM client constructor reading `POSTGRES_DSN`
- `internal/registry`: GORM-backed `Store` implementing the existing interface
- `internal/audit`: GORM-backed `Logger` writing to `audit_logs`
- Wire activation in `cmd/api/main.go` when DSN is set
- Migrations runner: apply `migrations/*.sql` on boot (or via separate cmd)

## B2. Real OIDC verifier

- `internal/oidc`: implement `Verifier` over `github.com/coreos/go-oidc/v3`
- JWKS fetch + cache; verify `iss`, `aud`, `exp`; map claims → `Identity`
- Activate when `OIDC_ISSUER` is set
- Multi-provider config (Azure AD, Okta, Keycloak, Google Workspace per BACKEND.md)

## B3. Redis pub/sub + Asynq workers

- `internal/redis`: `RedisPubSub` impl over `go-redis/v9`
- `app/jobs`: Asynq client + server, idempotency helpers, retry policy
- `cmd/worker` registers the first real handler (notification delivery?
  webhook retries?)
- `cmd/scheduler`: periodic task registration

## B4. Tenants + users + RBAC

- `app/tenants`: CRUD, suspend, per-tenant plugin enablement
- `app/users`: profile, role assignment
- `app/permissions`: role catalog + role→permission resolver; identity
  populates roles, RBAC produces the permission set the request sees

## B5. API plugin gateway

- `app/gateway`: per-plugin upstream registry, signed-request forwarding,
  rate limiting per (tenant, plugin), audit hooks on every forwarded call

## B6. Plugin SDK (Go)

- `pkg/sdk`: helpers for downstream Go plugin services — token verification
  against platform-issued JWTs, event publishing, event subscriptions,
  plugin manifest registration

## B7. Observability exporters

- `internal/telemetry`: Prometheus `client_golang` recorder, OpenTelemetry
  tracer; replace `NoopRecorder` / `NoopTracer` wiring in `cmd/api`

## B0. Framework extraction + generated, enforced docs — DONE (see docs/FRAMEWORK.md)

Phases 1–5 implemented plus a host-served `/docs` viewer, then extended: the
framework `github.com/neokarl/sdk-go` is service-agnostic; built-in service contracts are
per-service modules `platform/clients/{user,tenant,audit,auth}`; and there's a Go
plugin SDK (`service.New`/`client.Connect` + `user.GetUser`-style clients).
`tools/schemagen` emits `framework.json` / `manifest.schema.json` /
`llms.txt`; manifests are schema-validated at register; `make check` gates drift.
`projects/boilerplate` is the worked hybrid-plugin example. Remaining follow-ups:

- MF frontend plugin version of the `/docs` viewer (dogfood the plugin system)
- TS TypeDoc extractor for the `@platform/*` reference
- MCP server over the descriptor
- `buf breaking` baseline + framework publishing for out-of-workspace plugins

## B8. Secure the gRPC surface for internet / cross-cloud exposure

The built-in gRPC server is currently built for a *trusted mesh*: plaintext
transport and self-asserted, unverified caller identity. That's fine on a
private network but unsafe the moment gRPC is exposed publicly (plugins/services
may live in different clouds). Two blockers to fix before public exposure:

- **Plaintext transport** — `github.com/neokarl/sdk-go/client/dialer.go` dials with
  `insecure.NewCredentials()` and the server sets no TLS. Add TLS (server certs;
  SNI matching the advertised host).
- **Unverified identity** — `transport.extractIdentity` promotes
  `x-user-id` / `x-tenant-id` / `authorization` straight from request metadata
  into the auth + audit context (`identityBridge`), validating nothing. Any
  caller can impersonate any user/tenant. Derive identity from a *verified*
  credential instead; treat propagated user/tenant as a claim gated by the
  caller's authorization ("may service X act as user U in tenant T?").

Work:

- Peer authentication: **mTLS** (cert subject / SPIFFE ID = verified caller) or
  **signed workload tokens** (validate the `authorization` JWT in an
  interceptor), or both.
- Rewrite the identity interceptor to stop trusting raw metadata.
- Per-method authorization + edge hardening: per-peer rate limits, disable
  reflection on the public listener, confirm HTTP/2 end-to-end through ingress.
- Registry advertise address: `GRPCAdvertise` must become each service's public
  FQDN:port with a TLS-valid cert (not `localhost:9090`).
- **Topology decision (deferred):** (A) each service directly public with mTLS
  terminated in service/transport, vs (B) front it with an authenticated edge — e.g.
  cloudflared tunnels + Cloudflare Access (reuses the infra-plugin stack), so
  services stay private and peer auth happens at the edge. Keep two separate
  listeners regardless: the gRPC port wants mTLS/client-cert, which can't be
  imposed on the browser-facing REST port.

---

## Already done (reference)

**Frontend:** Permissions enforcement · Auth + user identity · Notifications ·
Global search · Shared UI (Toast, Tabs, Dialog, Icon) · Fluent UI swap ·
Plugin standalone mode · Plugin internal subdir structure · Repo
restructure to CLAUDE.md layout · Module Federation with shared singletons.

**Backend:** Echo server + middleware stack (request id, tenant, logger,
recover, CORS, auth, error handler) · Plugin manifest registry REST API ·
Audit log (in-memory) · Event broker (in-process) · Navigation aggregation ·
Health/Ready probes · DevVerifier identity · Frontend shell wired to
`/api/v1/plugins/manifests`.
