# CLAUDE.md

## Project Guidance

**This repository is the Go backend and nothing else.** Three things that used
to live here now sit in sibling repos under `platform/`:

| What | Where | Notes |
| --- | --- | --- |
| Go SDK | `../../platform/sdk/go` | module `github.com/neokarl/sdk-go`, joined in via `go.work` |
| TypeScript SDK | `../../platform/sdk/typescript` | `@neokarl/sdk`, published to GitHub Packages |
| Shell + example plugins | `../../platform/frontend` | the Module Federation host and remotes |

Because the Go SDK is outside this directory tree, `go build ./...` does **not**
reach it — use `go build ./... github.com/neokarl/sdk-go/...`, as the Makefile does.

When working in this repo:

* Read and follow `BACKEND.md` for backend services, APIs, data, security, and
  infrastructure decisions.
* Frontend guidance moved with the code — see `../../platform/frontend/FRONTEND.md`.
* Read and follow `docs/FRAMEWORK.md` for the framework-vs-host boundary
  (`github.com/neokarl/sdk-go` vs `internal/`), the plugin contract surface, and the
  generated/enforced docs system. Anything a plugin or AI agent consumes lives
  on the framework side; keep the boundary intact. (Design stage — see the doc.)
* A change crossing the frontend and backend boundary now crosses a repository
  boundary too. The contract between them is the service manifest — keep it
  explicit, and change both sides deliberately.
* If one document is missing or incomplete, follow the available document and
  preserve clear boundaries so the missing guidance can be added later.

## Document Ownership

* `BACKEND.md` owns backend service boundaries, persistence, APIs,
  authentication integrations, authorization sources of truth, audit logging,
  deployment/runtime services, and infrastructure-facing behavior.

## Working Rule

Before making architectural or cross-cutting changes, check the relevant
guidance document first. Prefer the local conventions described there over
introducing new patterns.
