# syntax=docker/dockerfile:1
# Platform image: builds the api + migrate binaries from the go.work workspace.
# Static binaries (CGO off) → distroless runtime.
#
# Build from the directory that CONTAINS both repos, with that directory as the
# context — not from this one:
#
#   cd ~/Code   # the directory holding plugin-architecture/ and platform/
#   docker build -f plugin-architecture/Dockerfile -t platform-api .
#
# Note the trailing `.`, not `..`. Getting that wrong makes the context your
# home directory, where neither repo is at the root, and the COPY lines below
# fail with a "not found" that reads like an ignore-file problem.
#
# The context has to include the SDK. go.work joins this module with
# github.com/neokarl/sdk-go at ../platform/sdk/go, so a build context rooted here
# cannot see it and ./cmd/api fails to resolve its imports. The two COPY lines
# below reproduce that sibling layout inside the image, and WORKDIR keeps the
# relative path in go.work correct.
#
# Once the SDK is published and tagged, this can go back to a self-contained
# `COPY . .` plus `go mod download`, and the go.work `use` line becomes a
# require + version.
#
# Ignores come from Dockerfile.dockerignore rather than .dockerignore: with the
# context one level up, the context root belongs to no repository, and BuildKit
# reads <dockerfile>.dockerignore in preference — which keeps the ignore list
# next to the Dockerfile and in version control.
FROM golang:1.26 AS build
WORKDIR /src

# Sibling layout, matching go.work's ../platform/sdk/go.
COPY platform/sdk/go/ ./platform/sdk/go/
COPY plugin-architecture/ ./plugin-architecture/

WORKDIR /src/plugin-architecture
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -o /out/api ./cmd/api && \
    go build -o /out/migrate ./cmd/migrate

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/api /out/migrate /usr/local/bin/
EXPOSE 8080 9090
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/api"]
