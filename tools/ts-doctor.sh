#!/usr/bin/env bash
# Fails when a backend declares something nothing uses: a config variable, a
# Deps field, an interface method, a query (ts help doctor). Run `just gen`
# first. Takes package patterns, as golangci-lint does, and only looks at the
# backends among them.
#
#   tools/ts-doctor.sh ./api/identityx/...
set -euo pipefail
cd "$(dirname "$0")/.."

dirs=()
for pattern in "$@"; do
  dir="${pattern#./}"
  dir="${dir%/...}"
  [ -f "$dir/api-spec.yml" ] || continue
  # Payssage keeps its repos until its rework lands; the check starts once
  # they are gone.
  [ -d "$dir/ports" ] && continue
  dirs+=("$dir")
done
[ ${#dirs[@]} -gt 0 ] || exit 0

# The same ts as `just gen`: the pinned one, or a go.work.dev's checkout.
case "${GOWORK:-}" in
  *go.work.dev) ts="github.com/TrieOH/ts/cmd/ts" ;;
  *) ts="github.com/TrieOH/ts/cmd/ts@v$TS_VERSION" ;;
esac
go run "$ts" doctor "${dirs[@]}"
