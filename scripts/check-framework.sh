#!/usr/bin/env bash
# check-framework.sh — enforce that the generated framework artifacts are in
# sync with the code. Regenerates protobuf + the docs descriptor into temp
# locations and fails if the committed output differs. Run in CI (and before
# committing) so the docs can never drift from the source.
#
# Note the `|| true` on the group summaries below. Under `set -e`, a bare
# `[ "$fail" -eq 0 ] && echo ok` is a top-level AND-list that returns non-zero
# once something has failed — which aborted the whole script at the first failing
# group, skipping every check after it and never printing the verdict. The exit
# code was still right; the report was a third of the story.
set -euo pipefail
cd "$(dirname "$0")/.."

# Every module in the workspace ./... does not reach: the SDK (outside this repo)
# and clients/* (nested modules). Keep in step with MODULES in the Makefile.
MODULES=(./... github.com/neokarl/sdk-go/... platform/clients/...)

fail=0

echo "==> generated contract artifacts up to date?"
tmp="$(mktemp -d)"
go run ./tools/schemagen -out "$tmp" >/dev/null
for f in framework.json manifest.schema.json llms.txt; do
  if ! diff -q "$tmp/$f" "internal/framework/data/$f" >/dev/null 2>&1; then
    echo "   STALE: internal/framework/data/$f — run: make gen-docs"
    fail=1
  fi
done
[ "$fail" -eq 0 ] && echo "   ok" || true

echo "==> buf lint"
go run github.com/bufbuild/buf/cmd/buf@latest lint || fail=1

echo "==> generated protobuf up to date?"
# Regenerate over a scratch copy of the generated clients and diff. The clients
# live in each client module under clients/<svc>/v1.
snap="$(mktemp -d)"
for svc in user tenant audit; do cp -R "clients/$svc/v1" "$snap/$svc-v1"; done
go run github.com/bufbuild/buf/cmd/buf@latest generate >/dev/null
protofail=0
for svc in user tenant audit; do
  if ! diff -rq "$snap/$svc-v1" "clients/$svc/v1" >/dev/null 2>&1; then
    echo "   STALE: clients/$svc/v1 — run: make gen-proto"
    protofail=1
    fail=1
  fi
done
[ "$protofail" -eq 0 ] && echo "   ok" || true

echo "==> build + vet"
buildfail=0
go build "${MODULES[@]}" || buildfail=1
go vet "${MODULES[@]}" || buildfail=1
[ "$buildfail" -eq 0 ] && echo "   ok" || fail=1

if [ "$fail" -ne 0 ]; then
  echo "FRAMEWORK CHECK FAILED"
  exit 1
fi
echo "FRAMEWORK CHECK PASSED"
