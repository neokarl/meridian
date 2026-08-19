# FRAMEWORK.md — the platform as a framework

Status: **implemented** (Phases 1–5 + a host-served docs viewer). The follow-up
items in Phase 6 (an MF frontend plugin, TypeDoc, an MCP server) remain open.
This document captures the decisions for turning the repo from "an application"
into "a framework with an application on top."

Audience: maintainers doing the refactor, plugin authors who will consume the
framework, and AI agents generating plugins for this platform.

---

## 1. Why

Today the repo reads as one application. In practice it is two things:

- **A framework** — the reusable surface that *plugins* and *integrators* build
  against. This is the durable, versioned, documented, enforced product.
- **A host application** — the platform server that runs, discovers, and fronts
  those plugins. Private; not for external consumption.

Plugins live in **their own Go modules** (e.g. the `c2` and `infra` plugins), so
"reusable" has a hard technical meaning: they can only import what is *not* under
`internal/`, across a module boundary. That constraint is the spine of this
document.

The goal is a **docs system generated from code and enforced by checks**, so
that plugin authors and AI agents always have an accurate, machine-readable
description of the contract they must satisfy — and so the contract cannot drift
from the implementation.

---

## 2. The boundary: `internal/` vs the SDK

| | `internal/` | `github.com/neokarl/sdk-go` |
| --- | --- | --- |
| Audience | the host application only | plugins + integrators (the framework) |
| Import rule | Go forbids external import | freely importable across modules |
| Contents | services impls, handlers, stores, wiring, plumbing, infra adapters | contracts, SDKs, service clients, service kit |
| Stability | changes freely with the app | versioned; breaking changes gated |

Go enforces the `internal/` half for free. The framework half is what we document
and enforce. It no longer lives in this repo at all: the Go SDK was extracted to
`../../platform/sdk/go` (the sibling `platform` repo), which makes the boundary a
filesystem fact rather than a convention. Nothing framework-facing remains in
this repo at all: the TypeScript SDK moved to `../../platform/sdk/typescript` and
the shell to `../../platform/frontend`.

### The boundary is currently violated

Co-locating protos put the **generated gRPC clients** (`userv1`, `tenantv1`,
`auditv1`) under `internal/<svc>/proto/v1`. Those clients are a *public
contract* — a plugin that calls the platform's UserService must import them.
Across modules Go refuses: `use of internal package … not allowed`. **Today a
plugin literally cannot call a platform service.** Fixing this is Phase 2.

---

## 3. Module topology

A `go.work` workspace spanning this repo (host `platform`) and the SDK module in
the sibling `platform` repo:

```
Code/
├── platform/sdk/go/  (module github.com/neokarl/sdk-go)  # THE FRAMEWORK — service-agnostic, its own repo
│   ├── service/                     #   SERVE — REST builder + gRPC server (GRPCServer)
│   ├── client/                      #   CALL — client.Connect, discovery/registry, REST invoke, gRPC dialer
│   ├── transport/                   #   SHARED — gRPC Identity + interceptors (+ future TLS/mTLS)
│   ├── auth/                        #   WHO + MAY — bearer verification, and entitlements (RPT)
│   ├── workflow/                    #   RUN — durable jobs; engine-agnostic (imports no engine SDK)
│   │   └── temporal/                #     the Temporal engine + the escape hatch to it
│   ├── events/                      #   TELL — Bus (durable, Streams) + Live/SSE (ephemeral tail)
│   ├── tenancy/                     #   ISOLATE — RLS policies, the Owned mixin, the gorm migrator/plugin/scope
│   ├── observability/               #   SEE — tracing/metrics wiring
│   ├── contracts/ errors/ middleware/            # cross-cutting
│   └── cmd/apidoc/                  #   generates the SDK's own Go API reference
└── services/meridian/
    ├── go.work                          # use . ../../platform/sdk/go ./clients/{user,tenant,audit,auth}
    ├── go.mod  (module platform)        # THE HOST: cmd/ + internal/ — app-only
    ├── internal/<svc>/proto/v1/*.proto  # proto SOURCE stays co-located (authoring)
    └── clients/                         # per-service CONTRACT modules (not the framework)
        ├── user/    (module platform/clients/user)    # v1/ (generated) + wrapper: user.GetUser
        ├── tenant/  (module platform/clients/tenant)
        ├── audit/   (module platform/clients/audit)
        └── auth/    (module platform/clients/auth)
```

Because the SDK module sits outside this repo's directory tree, `go build ./...`
no longer reaches it — the Makefile and `scripts/check-framework.sh` name
`github.com/neokarl/sdk-go/...` and `platform/clients/...` explicitly alongside `./...`.

**Dependency invariant (do not violate):**

```
plugins ──▶ github.com/neokarl/sdk-go   (framework: depends on nothing in the host, nothing service-specific)
plugins ──▶ platform/clients/<svc>  (only the ones it calls) ──▶ github.com/neokarl/sdk-go
host    ──▶ github.com/neokarl/sdk-go + platform/clients/<svc>/v1
```

The framework module imports nothing from the host **and nothing service-specific** —
`user`/`tenant`/`audit` are services, not framework, so their contracts live in
their own modules. A plugin pulls in only the framework plus the service
contracts it actually calls.

**Decisions locked:**

- Framework Go module path **`platform/sdk`** at `../../platform/sdk/go` (path≠dir,
  accepted — the directory is language-scoped, the module path is not; keeping
  the path stable across the extraction meant zero import churn).
- Built-in service contracts are **per-service modules** `platform/clients/{user,tenant,audit,auth}`
  at `clients/<svc>/` (path == dir). Each holds `v1/` (generated client) + an
  ergonomic wrapper package (`user.GetUser(ctx, id)`). Treated exactly like a
  third-party service's contract.
- Proto **source** stays at `internal/<svc>/proto/v1/*.proto`; buf generates the
  public client into `clients/<svc>/v1` via `out: .` + `module=platform`.
- **Dot-less module paths** (`platform`, `platform/clients/*`) aren't
  proxy-resolvable, so: in-repo builds rely on `go.work`; each module carries a
  `replace` for standalone tidy; external consumers (a plugin in `projects/`)
  declare a `replace` per module they use (replaces aren't transitive). The SDK
  is the exception — `github.com/neokarl/sdk-go` is a resolvable path, but it is
  still consumed via `replace` until it is published and tagged (see §8).

---

## 4. The contract surface (what gets documented + enforced)

Four sources of truth, all already present in the repo:

1. **The manifest contract** — `github.com/neokarl/sdk-go/contracts` (`ServiceManifest`,
   `APISpec`, `Permissions`, `Events`, `Navigation`, `Routes`, gRPC address /
   services). This is what a plugin *declares*. `contracts/service.go` already
   states the governing philosophy: *"backend is the source of truth, the
   frontend reads it."* Generalize that to everything here.
2. **gRPC / proto contracts** — the platform services a plugin *calls*
   (user/tenant/audit) and the shape a plugin's own service *implements and
   registers*.
3. **Go framework packages** — `service` (serve, incl. `Requires(scope)` per
   operation) / `client` (call, forwarding the caller's identity) / `transport`
   (shared gRPC) / `auth` (verify a bearer; resolve entitlements) / `workflow` +
   `workflow/temporal` (run durable jobs) / `events` (tell — durable bus and
   ephemeral live stream) / `lock` / `contracts` / `errors` / `middleware` — API
   reference.

   `tenancy` owns tenant isolation end to end: the policy installer and session
   setting, the `Owned` model mixin, and the gorm layer that makes them
   unavoidable — `Migrate`, `Plugin`, `Scoped`, `Verify`.

   Its reason for existing is enforcement. A tenant column each table's author
   has to remember is the same assumption row-level security was adopted to
   remove, so `tenancy.Migrate` refuses a model that isn't `tenancy.Owned` and
   installs the policy in the same call — a table and its policy are created
   together or not at all. Opting out is possible only by writing
   `tenancy.Unscoped(...)`, which a reviewer can grep for; a missing tenant
   column looks like nothing at all. See rule `data.tenancy.scoped`.

   **This is the one package that puts a third-party dependency in the core
   SDK's `go.mod`: gorm.** The alternative was a separate module, which keeps
   `github.com/neokarl/sdk-go` pure but splits one concern across two packages and stops
   `auth` from binding the tenant per request. Every service already uses gorm,
   so the boundary being defended was theoretical; the seam that still matters —
   `Execer`/`Queryer` — remains, so the policy primitives work against any
   driver.

   `workflow` carries an extra obligation the others don't: the SDK owns a
   workflow type whose **histories live in every adopting service**, so changes
   to it are additive only — never remove or reorder its activity calls, never
   rename an activity, gate anything new behind `workflow.GetVersion`. A breaking
   change there doesn't fail a build, it fails a replay in production.
4. **TS frontend SDK** — the single `@neokarl/sdk` package plugins build UI
   against. Documented in a later phase.

Plus the **enforced conventions**: `platformVersion` semver, permission-string
naming, the `[]T{}`-not-`nil` gotcha (empty slices must serialize to `[]`, never
`null`, or frontend `.map` crashes), the capability/permission model.

---

## 5. The generation model: code → machine descriptor → docs

Principle: **docs are a projection of generated artifacts, never hand-written
prose that can drift.**

`tools/schemagen` (in this repo, run by `make gen-docs`) emits the
machine-readable **contract artifacts** this host serves and enforces:

| Source | Tool | Output |
| --- | --- | --- |
| `contracts.ServiceManifest` | zero-dependency reflector in `schemagen` | `manifest.schema.json` (JSON Schema) |
| proto | `buf build -o` descriptor set | proto/gRPC section |
| enforcement-check registry | in-code registry of active checks | rules section |

**The SDK's Go API reference is deliberately not generated here.** It is
produced from the SDK's own source by `github.com/neokarl/sdk-go/cmd/apidoc` and
published on the docs site: a host repo documenting a library it merely imports
was backwards, and meant this tool had to reach into a sibling checkout to do
its job.

…aggregated into **`framework.json`**, plus a curated **`llms.txt`**
(token-efficient "how to build a plugin here" guide for agents, linking into the
JSON). The `manifest.schema.json` is special: it is simultaneously
documentation, the **runtime** manifest validator, and editor autocomplete for
authors — one artifact, three jobs.

### v1 scope (machine-descriptor-first, per decision)

Ship the three artifacts, committed to the repo and served over HTTP by the
host:

- `GET /api/v1/framework`        → `framework.json`
- `GET /manifest.schema.json`    → the JSON Schema
- `GET /llms.txt`                → the agent guide

No MCP server in v1. The descriptor is exactly the data an MCP server would
expose, so adding MCP later is additive — nothing is wasted.

### The rendered docs page (later phase)

A human-facing page renders the same `framework.json`. Strong dogfooding move:
**build it as a plugin** using the SDK, proving the framework can express its own
reference.

---

## 6. Enforcement — three layers

1. **No drift.** CI regenerates all artifacts and fails on any git diff (same
   pattern as `buf generate` + diff-check). The docs cannot lie about the code.
2. **No silent breakage.** Contract gates on merge: `buf breaking` for proto
   (already configured), `apidiff` / `gorelease` for the Go framework packages,
   JSON-Schema diff for the manifest.
3. **Runtime.** Every plugin manifest is validated against the generated JSON
   Schema at load (today only `platformVersion` semver is checked); permissions
   and capabilities are enforced. The documented rules are *applied*, not merely
   described.

### Governing principle

**A rule appears in the docs only because a check enforces it.** The rules
section of the descriptor is generated from the registry of active checks (each
with id, description, severity) — not authored prose. If a convention matters,
it becomes a check; if it is not a check, it does not appear as a rule. This is
what makes "detailed and enforced" true rather than aspirational.

Corollary (optional but recommended): the SDK's own `apidoc` fails if any
exported symbol in `github.com/neokarl/sdk-go` lacks a doc comment — so "detailed"
is mechanically enforced too, on the side of the boundary that owns the code.

---

## 7. Phased plan

Each phase ends with a green build.

- **Phase 1 — stand up `platform/sdk`. ✅** `packages/go.mod`
  (`module platform/sdk`) + root `go.work`; `platform/packages/…` →
  `platform/sdk/…` rewritten. Framework builds standalone.
- **Phase 2 — repoint the protos. ✅** (later moved to `platform/clients/<svc>/v1`, see §3/§9) `go_package` →
  `buf.gen.yaml` uses `module=platform/sdk` (not source_relative; today
  `module=platform`, see §3) so source stays
  in `internal/<svc>/proto/v1` while generated Go lands in `clients/<svc>/v1`.
  **Cross-module blocker (§2) resolved.**
- **Phase 3 — public-vs-host audit. ✅** No `SDK → internal` imports; all
  current SDK Go packages are framework. `middleware` kept framework
  (defines HTTP conventions plugin REST services share). No packages moved.
- **Phase 4 — `docsgen`. ✅** `platform/sdk/cmd/docsgen` emits `framework.json`,
  `manifest.schema.json`, `llms.txt` into `internal/framework/data`. Output is
  deterministic (sorted, no timestamps).
- **Phase 5 — serve + enforce. ✅** `internal/framework` embeds + serves the
  three artifacts at `/api/v1/framework`, `/manifest.schema.json`, `/llms.txt`
  (public, auth-skipped). Runtime manifest validation via
  `framework.ValidateManifest` wired into `registry.validate`. `make check`
  (`scripts/check-framework.sh`) enforces regen-diff + `buf lint` + build/vet.
- **Phase 6 — partial.** A host-served human docs viewer ships at `/docs`
  (renders the descriptor client-side). **Still open:** the viewer as a proper
  MF frontend plugin, a TS TypeDoc extractor for the `@platform/*` reference, and
  an MCP server over the descriptor.
- **Phase 7 — extract the SDK from the app repo. ✅** `packages/` (Go) moved to
  `../../platform/sdk/go`, alongside the future `sdk/python`. The module path
  `platform/sdk` was deliberately kept, so no import changed. `go.work` uses
  `../../platform/sdk/go` and each `clients/*/go.mod` replaces to
  `../../../../platform/sdk/go`.
- **Phase 8 — the rest of the split. ✅** The TypeScript SDK moved to
  `../../platform/sdk/typescript` (`@neokarl/sdk`) and the shell to
  `../../platform/frontend`; `services/` became `clients/`, saying what those
  modules are; the SDK's Go API reference is now generated from the SDK's own
  source by `github.com/neokarl/sdk-go/cmd/apidoc` and published on the docs site,
  leaving `tools/schemagen` here to generate only the manifest schema this host
  actually enforces.
  **Known break at the time:** the Dockerfile's `COPY . .` no longer saw the
  SDK — resolved in Phase 9.
- **Phase 9 — the module rename + the repo move. ✅** Two changes that
  invalidated every relative path and every module reference written above:
  - The framework module path changed from `platform/sdk` to **`github.com/neokarl/sdk-go`**.
    The dot-less path was never proxy-resolvable; the new one is, which is what
    makes publishing (§8) possible at all. Phase 7's "the module path was
    deliberately kept, so no import changed" no longer holds — imports were
    rewritten. `platform` (this host) and `platform/clients/*` stay dot-less.
  - This repo was renamed `plugin-architecture` → **`meridian`** and moved one
    level deeper, to `services/meridian`, alongside its sibling plugins. Every
    `../platform/...` became `../../platform/...`; `clients/*/go.mod` replaces
    went to `../../../../platform/sdk/go`.
  - The Phase 8 container break is fixed: `Dockerfile` now builds from `~/Code`
    as context and reproduces the sibling layout inside the image (`COPY
    platform/sdk/go/` + `COPY services/meridian/`), with `WORKDIR
    /src/services/meridian` keeping go.work's relative path correct. Ignores
    live in `Dockerfile.dockerignore` because the context root belongs to no
    repository.


### Notes from implementation

- `buf lint` STANDARD excepts `PACKAGE_DIRECTORY_MATCH` (proto source is
  co-located in `internal/` by design) and the tenant-proto response-naming
  rules (pre-existing shared `GetTenantResponse`; a separate contract change).
- Schema `required` checks key *presence*. Since a marshaled Go struct always
  emits its fields, the registry's semantic `validate` (empty-string, semver,
  conditional entry, api shape) is what catches empty values; the JSON Schema
  enforces types/enums and validates raw external JSON / editor tooling.
- `go.work` resolves `github.com/neokarl/sdk-go` locally; the root `go.mod` carries no
  `require` for it. Publishing the framework for out-of-workspace plugin
  modules (a real version + tag, or a `replace`) is a later step.

---

## 8. Open items

- **Resolved:** framework-vs-host split — all Go packages that were under
  `packages/` are framework (Phase 3), and they now live outside this repo
  entirely (Phase 7). `middleware`/`logger` kept framework. JSON Schema is
  generated by a zero-dependency reflector in `tools/schemagen` (no external lib);
  runtime validation uses `santhosh-tekuri/jsonschema/v6` in the host.
- **Resolved:** the container build, broken by the SDK extraction, was fixed in
  Phase 9 by widening the build context (see the `Dockerfile` header). Publishing
  the SDK — the other half of that decision — is still open, below.
- **Framework version** lives in `contracts.Version` (`0.1.0`); how it relates to
  the running-platform version checked by `platformVersion` is still to be
  formalized.
- **Publishing** `github.com/neokarl/sdk-go` for out-of-workspace plugin modules (version/tag
  or documented `replace`).
- **`buf breaking`** baseline (an image to diff against) — the check runs `buf
  lint` today but not breaking-change detection.
- **Phase 6 follow-ups:** MF frontend plugin, TS TypeDoc, MCP server.

---

## 9. The Go plugin SDK

The framework provides an ergonomic Go SDK so a plugin backend is "declare a
manifest, register APIs, Run" — no echo, no manual dialer.

**Serve — `github.com/neokarl/sdk-go/service`:**

```go
svc := service.New(manifest)                      // manifest is a Go value (source of truth)
svc.GET("item.list",   "/api/v1/items", listItems) // wires the route AND appends to the served manifest apis
svc.POST("item.create","/api/v1/items", createItem)
svc.Run(":8090")                                   // echo (hidden), middleware, /healthz, /service.manifest.json, shutdown
```

- Handlers take a framework-agnostic `service.Context` (`Bind`/`JSON`/`Param`/
  `Query`/`Ctx`/`Request`) — echo never leaks out.
- Errors use `service.NotFound/BadRequest/Internal`, rendered via the platform
  error envelope.
- **Anti-drift:** each `GET/POST/...` both wires the handler and adds the
  operation to the served manifest's `apis`, so contract and code can't diverge.

**Call — `github.com/neokarl/sdk-go/client` + `platform/clients/<svc>`:**

```go
client.Connect(platformURL)        // once, at startup (explicit — no ambient magic)
u, err := user.GetUser(ctx, id)      // dials the user service over gRPC behind the scenes
```

- `client.Connect` configures the shared dialer; the service wrapper packages
  (`user`, `tenant`, `audit`) use it. Calling a client before `Connect` returns
  a clear "not connected" error.
- Wrappers re-export the proto types (`user.User`), so a caller imports only the
  one service package.

**Manifest source of truth is the Go value** (per decision): the SDK serves it at
`/service.manifest.json`; a hybrid plugin's frontend fetches it from there rather
than shipping its own `service.manifest.json`.

`projects/boilerplate/` is the worked example (builds as a standalone external
module via `replace`). Service self-registration was **removed** — a plugin is
installed explicitly (Services page → `POST /api/v1/services`), not on boot.
