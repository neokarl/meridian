# Makefile — framework generation + verification entry points.
# The framework contract (proto clients + docs descriptor) is generated from
# source; `make gen` regenerates it, `make check` fails if it drifted.

BUF := go run github.com/bufbuild/buf/cmd/buf@latest

# Every module in the workspace that `go build ./...` does NOT reach:
#   - the SDK lives outside this repo (../../platform/sdk/go, wired in via go.work)
#   - clients/* are nested modules, and ./... never descends into those
#
# That second one is not pedantry. The client wrappers once sat broken against a
# removed SDK function through several "green" builds, because nothing named
# them. If you add a module, add it here.
MODULES := ./... github.com/neokarl/sdk-go/... platform/clients/...

.PHONY: gen gen-proto gen-docs docs-preview check build vet fmt certs

## gen: regenerate all framework artifacts (proto clients + docs descriptor)
gen: gen-proto gen-docs

## gen-proto: regenerate the public gRPC clients into each client module (clients/<svc>/v1)
gen-proto:
	$(BUF) generate

## gen-docs: regenerate manifest.schema.json, framework.json, llms.txt
gen-docs:
	go run ./tools/schemagen

## certs: generate a dev PKI (CA + server + per-service client certs) into ./certs
certs:
	go run ./tools/certgen

## docs-preview: serve the docs viewer at http://localhost:8090/docs (no database)
docs-preview:
	go run ./cmd/docspreview

## check: verify generated artifacts are in sync + build + vet (CI gate)
check:
	./scripts/check-framework.sh

build:
	go build $(MODULES)

vet:
	go vet $(MODULES)

fmt:
	gofmt -w internal cmd tools clients migrations
