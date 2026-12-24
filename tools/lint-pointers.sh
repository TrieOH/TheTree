#!/usr/bin/env bash
# Runs our newpointer check (tools/go/newpointer) over the given Go packages,
# from the repo root. go vet caches the result per package.
#
#   tools/lint-pointers.sh ./api/identityx/...
#   tools/lint-pointers.sh --fix ./api/identityx/...
set -euo pipefail

bin="$(mktemp -d)"
trap 'rm -r "$bin"' EXIT
go build -o "$bin/newpointer" ./tools/go/newpointer/cmd

if [ "${1:-}" = "--fix" ]; then
  shift
  "$bin/newpointer" -fix "$@"
else
  go vet -vettool="$bin/newpointer" "$@"
fi
