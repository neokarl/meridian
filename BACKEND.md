# CLAUDE.md

## Project Overview

This project is an enterprise-grade plugin platform built in Go that allows independent web applications and services to integrate into a centralized platform dynamically without requiring recompilation or redeployment of the core platform.

The platform acts as:

* A centralized enterprise portal
* A plugin runtime and integration framework
* An identity-aware gateway
* An event-driven orchestration layer
* A shared UI and backend capability provider

The architecture is designed to support:

* Dynamic plugin installation
* Multi-tenant enterprise environments
* Independent plugin deployment
* Shared authentication and authorization
* Shared navigation and UI composition
* Cross-plugin communication
* Event-driven integrations
* Runtime extensibility

---

# Core Principles

## 1. Plugins Are Independent Applications

Plugins are standalone applications/services.

They:

* Have independent deployment lifecycles
* May use their own tech stack
* May expose UI
* May expose APIs
* May subscribe to platform events
* May communicate with other plugins through the platform

The core platform must never directly embed plugin business logic.

---

## 2. Runtime Extensibility

The platform must support:

* Installing plugins at runtime
* Enabling/disabling plugins dynamically
* Updating plugin versions independently
* Loading plugin navigation dynamically
* Rendering plugin UI dynamically
* Registering routes dynamically

The platform frontend must not require recompilation when new plugins are installed.

---

## 3. Platform-As-A-Host

The platform acts as:

* Authentication provider
* Authorization provider
* Plugin orchestrator
* Shared component provider
* Event broker
* API gateway
* Audit logger

Plugins are consumers of platform capabilities.

---

## 4. Secure By Default

All plugin interactions must be:

* Authenticated
* Authorized
* Audited
* Rate-limited
* Isolated
* Validated

Plugins are untrusted by default.

---

## 5. Multi-Tenant Ready

All platform services must support:

* Tenant isolation
* Tenant-aware permissions
* Tenant-aware plugin enablement
* Tenant-aware configuration

Never assume single-tenant behavior.

### How isolation is actually enforced

Tenant scoping is not a `WHERE` clause each query is trusted to remember. It is
Postgres row-level security, and the framework makes the column and the policy
arrive together:

* Embed `tenancy.Owned` in the row struct — that is the `tenant_id` column, its
  `NOT NULL` and its index.
* Migrate with `tenancy.Migrate(ctx, db, models...)`, which **refuses** a model that
  isn't tenant-owned and installs the policy in the same call. A table that
  genuinely belongs to no tenant is exempted with `tenancy.Unscoped(model)` — a
  visible act, not an omission.
* Read and write inside `tenancy.Scoped(ctx, db, fn)`, which sets the session
  variable the policy reads, per transaction. Inserts fill `tenant_id`
  themselves; a create with no tenant on the context fails rather than guessing.
* Guard boot with `tenancy.MustBeSound(ctx, db)` — it refuses to start when the
  policies are missing or the connected role bypasses row security.

Two things worth knowing before trusting any of the above:

* **A superuser bypasses row security entirely**, and `FORCE` doesn't change
  that. While every service connects as the shared `platform` superuser the
  policies are correct but inert — `MustBeSound` will say so. Per-service roles
  are what switch the guarantee on.
* Never gate anything on `middleware.TenantIDFrom`. It reads the `X-Tenant-ID`
  header, which the caller chooses. The enforced value comes from
  `auth.Verifier.TenantOf`, which resolves it from a verified token.

---

# Technology Stack

## Backend

```yaml
Language: Go
Framework: Echo
Database: PostgreSQL
ORM: GORM
Queue/Event Bus: Redis
Background Jobs: Asynq
Authentication: OIDC
Cache: Redis
```

---

# High-Level Architecture

```text
                    ┌─────────────────────┐
                    │     Web Frontend    │
                    └──────────┬──────────┘
                               │
                               ▼
                    ┌─────────────────────┐
                    │   Platform Gateway  │
                    │       (Echo)        │
                    └──────────┬──────────┘
                               │
        ┌──────────────────────┼──────────────────────┐
        ▼                      ▼                      ▼
┌──────────────┐      ┌──────────────┐      ┌──────────────┐
│ Plugin A     │      │ Plugin B     │      │ Plugin C     │
│ External App │      │ External App │      │ External App │
└──────────────┘      └──────────────┘      └──────────────┘

                               │
                               ▼
                    ┌─────────────────────┐
                    │     Redis Bus       │
                    └─────────────────────┘
```

---

# Backend Repository Structure

The backend is the Go module rooted at the repo root (`go.mod` here). It
This repo is Go only. Everything else lives in the sibling `platform` repos:
the Go SDK (module `github.com/neokarl/sdk-go`) at `../../platform/sdk/go`, joined in via
`go.work`; the frontend shell and example plugins at `../../platform/frontend`; and
the TypeScript SDK (`@neokarl/sdk`) at `../../platform/sdk/typescript`.

```text
services/meridian/                    # repo root + Go module (module: platform)
├── go.mod, go.sum
├── go.work, go.work.sum             # joins the SDK at ../../platform/sdk/go + ./clients/*
├── .env, .env.example
├── Makefile, Dockerfile
│
├── cmd/                             # runtime entrypoints
│   ├── api/
│   ├── worker/
│   ├── scheduler/
│   ├── migrate/
│   └── docspreview/
│
├── internal/                        # everything private to the module
│   ├── app/                         #   composition root: wires services, HTTP, gRPC
│   ├── auth/                        #   the authentication boundary (session, bff, validator)
│   ├── users/ tenants/              #   domain services; proto source in <svc>/proto/v1/
│   ├── audit/ navigation/ permissions/ registry/
│   ├── keycloak/                    #   infra adapter: Keycloak Admin + Authz APIs
│   ├── config/ gateway/ health/ graphql/ framework/
│   └── authz/ store/                #   shared helpers
│
├── clients/                         # per-service CONTRACT modules, each its own go.mod
│   ├── user/    (module platform/clients/user)
│   ├── tenant/  (module platform/clients/tenant)
│   ├── audit/   (module platform/clients/audit)
│   └── auth/    (module platform/clients/auth)
│
├── tools/                           # build-time only, not shipped
│   ├── certgen/
│   └── schemagen/
│
├── certs/                           # dev PKI generated by `make certs`
├── migrations/
├── docs/                            # FRAMEWORK.md, README.md
└── scripts/                         # check-framework.sh, dev.sh
```

---

# Frontend Architecture

The frontend is a dynamic shell application.

The frontend:

* Dynamically renders plugin navigation
* Dynamically loads plugin pages
* Dynamically injects plugin routes
* Shares UI components with plugins
* Shares authentication context
* Shares permissions context

Plugins should not require rebuilding the frontend.

---

# Plugin Architecture

## Plugin Types

### 1. UI Plugins

Expose:

* Pages
* Navigation
* Dashboards
* Widgets
* Settings pages

### 2. API Plugins

Expose:

* APIs
* Integrations
* Automation
* Background processing

### 3. Hybrid Plugins

Expose:

* UI
* APIs
* Event subscriptions
* Background jobs

---

# Plugin Manifest

Every plugin must expose a manifest.

Example:

```json
{
  "id": "jira-plugin",
  "name": "Jira Integration",
  "version": "1.0.0",
  "type": "hybrid",
  "entrypoint": "https://jira-plugin.company.com",
  "navigation": [
    {
      "label": "Jira",
      "path": "/jira"
    }
  ],
  "permissions": [
    "jira.read",
    "jira.write"
  ],
  "events": [
    "ticket.created",
    "ticket.updated"
  ]
}
```

---

# Plugin Lifecycle

## Install

Platform validates:

* Manifest
* Connectivity
* Version compatibility
* Required permissions

## Enable

Platform:

* Registers routes
* Registers navigation
* Registers events

## Disable

Platform:

* Removes plugin access
* Removes navigation
* Stops event delivery

## Upgrade

Platform:

* Validates compatibility
* Migrates configuration if required
* Maintains rollback support

---

# Plugin Communication

Plugins must never communicate directly.

All communication must pass through the platform.

## Communication Methods

### 1. REST

```text
Plugin A → Platform Gateway → Plugin B
```

### 2. Events

Two surfaces in `github.com/neokarl/sdk-go/events`, chosen by **what the reader needs**, not by
what is convenient. Picking the wrong one is the mistake this split exists to
prevent.

```text
events.Bus                              events.Live[T]
durable · at-least-once · replayable    ephemeral · lossy · broadcast
Redis Streams + consumer groups         Redis pub/sub
one member of a group gets each event   every subscriber gets every event
        ↓                                       ↓
another service must not miss it        a live tail: progress, tokens
e.g. scan.completed → notifications,    e.g. 13k progress ticks feeding an
     audit, other plugins                    open browser stream (events.SSE)
```

A live tail is **not** a projection of the durable bus. Consumer groups deliver
each message to one member, while a browser stream needs broadcast — projecting
SSE off Streams would mean a consumer group per open connection, created and
collected per connection. And at-least-once + replay is wrong for a tail: on
reconnect a client wants current state, which `events.SSE`'s `Initial` snapshot
gives it, not a thousand replayed ticks.

`events.SSE[T]` owns the transport — headers, the connect prime, keepalive
(proxies drop quiet connections), framing, and an `IsFinal` predicate that ends a
stream when the work is done. Authorization stays with the caller: who may read a
stream is a question only the service can answer.

### 2b. Authorization

A service declares what it defines; the platform provisions it; the service
enforces it. The same two strings run the whole way through:

```go
// manifest — provisioned into Keycloak on install and refresh
Authz: &contracts.ServiceAuthz{
    Scopes: []string{"webtools.read", "webtools.write"},
    Roles: []contracts.AuthzRole{
        {Name: "webtools-viewer",   Grants: []string{"webtools.read"}},
        {Name: "webtools-operator", Grants: []string{"webtools.read", "webtools.write"}},
    },
}

// route — enforced per operation
svc.GET("scan.get", "/api/v1/scans/:id", h.getScan, service.Requires("webtools.read"))
```

At request time a plugin resolves the caller's scopes itself, by asking Keycloak
(`auth.Verifier.Entitlements`, the UMA RPT grant, cached briefly per token). It
does **not** trust an upstream header: every plugin is directly reachable on its
own port, so a header would be self-granted trivially.

Note the asymmetry the SDK deliberately papers over: inside a plugin,
`mw.UserPermissionsFrom` holds realm **roles**, while in the host it holds RPT
**scopes**. Use `auth.Verifier.Allowed` / `service.Requires` in a plugin and the
distinction stops mattering.

**Enforcement fails closed** — a policy engine that cannot answer yields 503, not
access — and is inert until `OIDC_ISSUER` is configured, which both the service
and the SDK announce at startup so "auth is off" is never silent.

**Service-to-service calls carry the caller.** `client.Invoke` forwards the bearer
from the context, mirroring `transport.ClientUnary` for gRPC, so a plugin acting
for a user is limited to what that user may do. A call with no identity is
anonymous and will be refused by any service that authorizes — correct, since it
is acting for no one.

> **Decision strategy.** A resource server must aggregate its permissions
> AFFIRMATIVE (any grant wins). Keycloak defaults to UNANIMOUS, under which two
> roles overlapping on one scope deny each other — a viewer and an operator both
> granting `read` means holding either alone is refused, while a scope only one
> role grants still works. The provisioner now sets this; the symptom otherwise is
> "writes work, reads 403".

### 3. Durable jobs

Work that must survive a restart goes through `github.com/neokarl/sdk-go/workflow`. Services
own their own config and run their own workers — the platform is a **library
here, not a job service**.

```text
service code                     sdk-go/workflow                engine
──────────────                   ───────────────                ──────
eng.Submit(ctx, wf.Job{...})  →  Engine (no engine types)   →   workflow/temporal
wf.Handle(eng, name, Handler)    Job · Handler · Retry           worker lifecycle
                                                                 heartbeat · build ids
```

The split is deliberate. *Running* a job — "start this under this id, with this
timeout and retry policy" — has a shape that survives changing engines, so
service code is written against it and never names Temporal. *Authoring* a
workflow does not: engines differ in determinism rules, replay, history limits,
signals and child workflows. That surface lives in `workflow/temporal`, which you
import on purpose, and it returns real Temporal types so nothing is out of reach.
Reaching for it is a one-way door — that workflow's history is engine-shaped
forever — which is the right trade for a genuine DAG and the wrong one for
ordinary work.

Two guarantees a service gets for free, both bought with production incidents:
**heartbeats on a timer** (work that produces nothing for minutes is still alive;
tying liveness to output got healthy work killed) and **`Handler.OnFail`**, which
records a terminal outcome once retries are exhausted or the job is cancelled —
without it a domain record says "running" forever, because at that moment no
service code is running to say otherwise.

Because the SDK owns a workflow type whose histories live in every adopting
service, changes to it are **additive only**: never remove or reorder its activity
calls, never rename an activity, gate anything new behind `workflow.GetVersion`.

---

# Authentication

Authentication uses OIDC.

Supported providers:

* Azure AD
* Okta
* Keycloak
* Google Workspace

The platform owns:

* Session validation
* Access tokens
* Claims mapping
* Tenant mapping
* Role mapping

Plugins trust platform-issued identity context.

---

# Authorization Model

Authorization is:

* Role-based
* Permission-based
* Tenant-aware

The platform is the source of truth.

Plugins must never implement independent identity systems.

---

# Event Architecture

Redis is used for:

* Event streaming
* Pub/Sub
* Async orchestration
* Background processing

Example events:

```text
user.created
user.deleted
plugin.installed
ticket.created
finding.created
deployment.completed
```

---

# Background Jobs

Asynq is used for:

* Webhook retries
* Synchronization
* Scheduled tasks
* Notification delivery
* Plugin automation

Workers must:

* Be idempotent
* Be retry-safe
* Be observable
* Support cancellation

---

# Observability

All services must support:

* Structured logging
* Metrics
* Tracing
* Health checks
* Audit logging

Required:

* Request ID propagation
* Tenant ID propagation
* Correlation IDs

---

# Security Requirements

## Required

* OIDC authentication
* RBAC enforcement
* Input validation
* Request signing
* Rate limiting
* Audit logging
* TLS everywhere

## Forbidden

* Direct DB access between plugins
* Shared secrets in code
* Hardcoded credentials
* Cross-plugin bypass communication

---

# Database Guidelines

## PostgreSQL Is Source Of Truth

Use PostgreSQL for:

* Plugin metadata
* Tenants
* Users
* Permissions
* Audit logs
* Configurations

## Redis Is Ephemeral

Do not use Redis as persistent storage.

Redis is only for:

* Events
* Queues
* Cache
* Distributed locks

---

# Coding Standards

## Go Standards

* Use context.Context everywhere
* Never ignore errors
* Use structured logging
* Prefer composition over inheritance
* Keep handlers thin
* Business logic belongs in services

## Echo Standards

* Middleware-first architecture
* Centralized error handling
* Request validation required
* No business logic in handlers

---

# API Standards

## REST Conventions

```text
/api/v1/plugins
/api/v1/tenants
/api/v1/users
/api/v1/events
```

## Response Format

```json
{
  "success": true,
  "data": {},
  "error": null
}
```

---

# Plugin SDK Goals

The SDK should provide:

* Authentication helpers
* Event publishing
* Event subscriptions
* Plugin registration
* Navigation registration
* Shared contracts
* Retry helpers

---

# Future Roadmap

## Phase 1

* Core platform
* Plugin registry
* Dynamic navigation
* OIDC auth
* Redis events

## Phase 2

* Plugin marketplace
* Plugin SDK
* Event subscriptions
* Tenant isolation improvements

## Phase 3

* Plugin sandboxing
* WASM runtime
* Workflow automation
* Distributed orchestration

## Phase 4

* Multi-region deployment
* Plugin billing
* Enterprise governance
* Advanced policy engine

---

# Non-Goals

The platform is NOT:

* A monolith
* A direct Go plugin runtime
* A shared database system
* A tightly coupled microservice mesh

---

# Development Philosophy

Prioritize:

1. Runtime extensibility
2. Isolation
3. Stability
4. Observability
5. Security
6. Tenant safety
7. Developer experience

Avoid:

* Tight coupling
* Shared state
* Direct plugin dependencies
* Rebuild requirements for extensions
* Platform-specific plugin assumptions
