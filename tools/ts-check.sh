#!/usr/bin/env bash
# Proves ts/ can leave this repo as a plain folder move (ADR-0025): copies
# ts/ alone into a temp dir and builds and tests both of its modules there
# with GOWORK=off, so nothing can resolve through go.work or a path outside
# the folder.
#
# One reach outside ts/ is allowed, because it is a module of its own that
# gets a release before the move: the IdentityX Go SDK. Its replace
# directives are pointed at this repo's copy by absolute path. Any other
# replace that leaves ts/ fails the check.
#
# usage: tools/ts-check.sh   (or: just ts-check)
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
sdk_mod=github.com/TrieOH/TheTree/sdk/go/IdentityX
tmp=$(mktemp -d "${TMPDIR:-/tmp}/ts-check.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

cp -r "$root/ts" "$tmp/ts"
fail=0
for mod in ts ts/kit; do
	dir="$tmp/$mod"
	# Every replace must stay inside ts/, except the SDK's.
	while read -r path target; do
		[ -n "$path" ] || continue
		if [ "$path" = "$sdk_mod" ]; then
			(cd "$dir" && go mod edit -replace="$sdk_mod=$root/sdk/go/IdentityX")
			continue
		fi
		resolved=$(cd "$dir" && realpath -m "$target")
		case "$resolved" in
			"$tmp/ts" | "$tmp/ts/"*) ;;
			*)
				echo "ts-check: $mod/go.mod replaces $path with $target, outside ts/" >&2
				fail=1
				;;
		esac
	done < <(cd "$dir" && go mod edit -json | jq -r '.Replace // [] | .[] | "\(.Old.Path) \(.New.Path)"')
done
[ "$fail" = 0 ] || exit 1

for mod in ts/kit ts; do
	echo "==> $mod (GOWORK=off)"
	(cd "$tmp/$mod" && GOWORK=off GOFLAGS=-mod=mod go build ./... && GOWORK=off GOFLAGS=-mod=mod go vet ./... && GOWORK=off GOFLAGS=-mod=mod go test -short -count=1 ./... >/dev/null)
done
echo "ts-check: ts/ builds and tests on its own"
