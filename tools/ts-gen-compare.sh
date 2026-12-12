#!/usr/bin/env bash
# Temporary (ts proving branch): proves `ts gen` writes exactly what
# tools/go/generate.sh writes, for every Backend under api/. It generates
# with generate.sh, keeps a copy, moves every generated file aside, runs
# ts gen from nothing, and diffs the two. Exit 0 only when they match.
#
# usage: tools/ts-gen-compare.sh
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/ts-gen-compare.XXXXXX")
trap 'rm -rf "$work"' EXIT
cd "$root"

backends=$(for d in api/*/api-spec.yml; do basename "$(dirname "$d")"; done)

# snap DEST: copy every generated file (and go.mod/go.sum, which gen edits).
snap() {
	for s in $backends; do
		(cd "api/$s" && find . \( -name '*.gen.go' -o -name 'api-spec.gen.yml' -o -path './cloudflare/src/routes.ts' -o -name go.mod -o -name go.sum \) \
			-not -path '*/node_modules/*' -print0 | while IFS= read -r -d '' f; do
			mkdir -p "$1/$s/$(dirname "$f")"
			cp "$f" "$1/$s/$f"
		done)
	done
}

sqlc generate
for s in $backends; do tools/go/generate.sh "api/$s" >/dev/null; done
snap "$work/sh"

for s in $backends; do
	(cd "api/$s" && find . \( -name '*.gen.go' -o -name 'api-spec.gen.yml' \) -not -path '*/node_modules/*' -not -path './internal/sqlc/*' -print0 | while IFS= read -r -d '' f; do
		mkdir -p "$work/aside/$s/$(dirname "$f")"
		mv "$f" "$work/aside/$s/$f"
	done)
done
(cd api && go run github.com/TrieOH/ts/cmd/ts gen >/dev/null)
snap "$work/ts"

diff -r "$work/sh" "$work/ts"
echo "ts-gen-compare: ts gen matches generate.sh for: $(echo $backends)"
