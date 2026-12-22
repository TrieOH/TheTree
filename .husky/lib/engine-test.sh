#!/bin/bash
# Regression suite for .husky/lib/engine.sh — synthetic diffs, no repo state
# touched. Run from the repo root:
#
#   .husky/lib/engine-test.sh
#
# Prints one "ok <case> → <result>" line per case and exits non-zero on any
# FAIL.
set -u
cd "$(git rev-parse --show-toplevel)"
ENGINE_TMP=$(mktemp -d); trap 'rm -rf "$ENGINE_TMP"' EXIT
. .husky/lib/engine.sh

fail=0
check() { # check <desc> <expected> <actual>
    if [ "$2" = "$3" ]; then echo "ok   $1 → $3"; else echo "FAIL $1 → got '$3', want '$2'"; fail=1; fi
}

scope_of() { printf '%s\n' "$@" >"$ENGINE_TMP/l"; engine_scope "$ENGINE_TMP/l"; }
targets_of() { printf '%s\n' "$@" >"$ENGINE_TMP/l"; engine_targets "$ENGINE_TMP/l"; }

check "single api"            "payssage"          "$(scope_of api/payssage/main.go)"
check "two apis"              "apis"              "$(scope_of api/payssage/a.go api/identityx/b.go)"
check "single front"          "univents-ui"       "$(scope_of front/univents/src/x.ts)"
check "two fronts"            "fronts"            "$(scope_of front/univents/a.ts front/payssage/b.ts)"
check "lib-go"                "lib-go"            "$(scope_of lib/go/errx/e.go)"
check "one lib/ts member"     "lib-ts"            "$(scope_of lib/ts/front-core/i.ts)"
check "two lib/ts members"    "libs-ts"           "$(scope_of lib/ts/front-core/i.ts lib/ts/ui-base/b.ts)"
check "lib mix go+ts"         "libs"              "$(scope_of lib/go/e.go lib/ts/ui-base/b.ts)"
check "tools-go"              "tools-go"          "$(scope_of tools/go/strictmount/main.go)"
check "tools/ js script"      "root"              "$(scope_of tools/check-package-boundaries.mjs)"
check "tools-go + lib-go"     "root"              "$(scope_of tools/go/a.go lib/go/b.go)"
check "single sdk-ts"         "sdk-ts-identityx"  "$(scope_of sdk/ts/identityx/s.ts)"
check "two sdk-ts"            "sdks-ts"           "$(scope_of sdk/ts/identityx/s.ts sdk/ts/payssage/p.ts)"
check "two sdk-go"            "sdks-go"           "$(scope_of sdk/go/IdentityX/a.go sdk/go/Payssage/b.go)"
check "sdk mix go+ts"         "sdks"              "$(scope_of sdk/go/IdentityX/a.go sdk/ts/payssage/p.ts)"
check "case-kept Payssage"    "sdk-ts-Payssage"   "$(scope_of sdk/ts/Payssage/x.ts)"
check "api+front"             "root"              "$(scope_of api/payssage/a.go front/univents/b.ts)"
check "docs only"             "docs"              "$(scope_of docs/adr/x.md)"
check "README only"           "docs"              "$(scope_of README.md)"
check "patch note + image"    "docs"              "$(scope_of docs/patch-notes/identityx.md assets/patch-notes/identityx/a.webp)"
check "infra only"            "infra"             "$(scope_of compose.yml)"
check "docs+infra"            "root"              "$(scope_of docs/x.md compose.yml)"
check "go.work alone"         "root"              "$(scope_of go.work)"
check "go.work + api"         "root"              "$(scope_of go.work api/payssage/a.go)"
check "misc root file"        "root"              "$(scope_of orval.config.ts)"
check "univents-solid scope"  "univents-solid-ui" "$(scope_of front/univents-solid/src/a.ts)"

t=$(targets_of go.work)
echo "$t" | grep -q '^go:api/payssage$'      && echo "ok   broad-go hits api"    || { echo "FAIL broad-go api"; fail=1; }
echo "$t" | grep -q '^go:lib/go$'            && echo "ok   broad-go hits lib/go" || { echo "FAIL broad-go lib/go"; fail=1; }
echo "$t" | grep -q '^ts:'                   && echo "FAIL broad-go leaked ts"   || echo "ok   broad-go has no ts"
echo "$t" | grep -q '^go:tools/go$'          && echo "ok   broad-go hits tools/go" || { echo "FAIL broad-go tools/go"; fail=1; }
[ "$(echo "$t" | grep -c '^go:')" -eq 8 ]    && echo "ok   broad-go = 8 go members" || { echo "FAIL broad-go count: $(echo "$t"|grep -c '^go:')"; fail=1; }

t=$(targets_of bun.lock)
echo "$t" | grep -q '^ts:front/identityx$'   && echo "ok   broad-ts hits front"  || { echo "FAIL broad-ts front"; fail=1; }
echo "$t" | grep -q 'univents-solid'         && { echo "FAIL broad-ts hit univents-solid"; fail=1; } || echo "ok   broad-ts skips univents-solid"
echo "$t" | grep -q '^go:'                   && { echo "FAIL broad-ts leaked go"; fail=1; } || echo "ok   broad-ts has no go"

t=$(targets_of front/univents-solid/src/a.ts)
[ "$t" = "ts:front/univents-solid" ]         && echo "ok   solid direct target"  || { echo "FAIL solid: '$t'"; fail=1; }

t=$(targets_of api/payssage/x.go lib/ts/orval/y.ts front/univents-solid/z.ts)
echo "$t" | sort | tr '\n' ' '; echo
[ "$(echo "$t" | wc -l)" -eq 3 ]             && echo "ok   union targets"        || { echo "FAIL union: $t"; fail=1; }

check "valid: payssage"        "0" "$(engine_valid_scope payssage >/dev/null 2>&1; echo $?)"
check "valid: univents-ui"     "0" "$(engine_valid_scope univents-ui >/dev/null 2>&1; echo $?)"
check "valid: univents-solid-ui" "0" "$(engine_valid_scope univents-solid-ui >/dev/null 2>&1; echo $?)"
check "valid: sdk-go-IdentityX" "0" "$(engine_valid_scope sdk-go-IdentityX >/dev/null 2>&1; echo $?)"
check "valid: sdk-ts-Payssage" "0" "$(engine_valid_scope sdk-ts-Payssage >/dev/null 2>&1; echo $?)"
check "valid: infra"           "0" "$(engine_valid_scope infra >/dev/null 2>&1; echo $?)"
check "invalid: nope"          "1" "$(engine_valid_scope nope >/dev/null 2>&1; echo $?)"
check "invalid: not-a-scope" "1" "$(engine_valid_scope not-a-scope >/dev/null 2>&1; echo $?)"

# scope list prints scope names, not paths (apis are bare names)
printf '%s\n' "$(engine_all_scopes)" | grep -q '^  api/' \
    && { echo "FAIL scope list leaks paths (api/…)"; fail=1; } \
    || echo "ok   scope list has no api/ paths"
printf '%s' "$(engine_all_scopes)" | grep -qx '  identityx' \
    && echo "ok   scope list shows bare api names" \
    || { echo "FAIL scope list missing bare 'identityx'"; fail=1; }

# commit-msg: the message part is mandatory (empty/blank after the colon)
for bad in 'feat(payssage):' 'feat(payssage):   '; do
    printf '%s\n' "$bad" >"$ENGINE_TMP/msg"
    sh .husky/commit-msg "$ENGINE_TMP/msg" >/dev/null 2>&1 \
        && { echo "FAIL commit-msg accepted '$bad'"; fail=1; } \
        || echo "ok   commit-msg rejects '$bad'"
done

# description (body) is capped at 500 chars
printf 'feat(payssage): x\n\n' >"$ENGINE_TMP/msg"; head -c 249 /dev/zero | tr '\0' A >>"$ENGINE_TMP/msg"; printf '\n' >>"$ENGINE_TMP/msg"
sh .husky/commit-msg "$ENGINE_TMP/msg" >/dev/null 2>&1 \
    && echo "ok   commit-msg accepts 249-char description" \
    || { echo "FAIL commit-msg rejected 249-char description"; fail=1; }
printf 'feat(payssage): x\n\n' >"$ENGINE_TMP/msg"; head -c 251 /dev/zero | tr '\0' A >>"$ENGINE_TMP/msg"; printf '\n' >>"$ENGINE_TMP/msg"
sh .husky/commit-msg "$ENGINE_TMP/msg" >/dev/null 2>&1 \
    && { echo "FAIL commit-msg accepted 251-char description"; fail=1; } \
    || echo "ok   commit-msg rejects 251-char description"

exit $fail
