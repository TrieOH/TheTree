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

products_of() { printf '%s\n' "$@" >"$ENGINE_TMP/l"; engine_products "$ENGINE_TMP/l" | tr '\n' ' '; }

# one product
check "product: api"             "payssage"    "$(scope_of api/payssage/main.go)"
check "product: website"         "univents-ui" "$(scope_of front/univents/src/x.ts)"
check "product: Solid website"   "univents-ui" "$(scope_of front/univents-solid/src/a.ts)"
check "product: api + website"   "identityx"   "$(scope_of api/identityx/a.go front/identityx-solid/b.ts)"
check "product: website + sdk"   "identityx"   "$(scope_of front/identityx-solid/b.ts sdk/ts/identityx-solid/s.ts)"
check "product: Go sdk"          "identityx"   "$(scope_of sdk/go/IdentityX/a.go)"
check "product: ts client"       "informd"     "$(scope_of lib/ts/informd/i.ts)"
check "product + everything else" "identityx"  "$(scope_of api/identityx/a.go lib/go/e.go .github/workflows/deploy.yml docs/x.md go.work.sum orval.config.ts front/portal/a.ts)"
check "website + docs + lock"    "identityx-ui" "$(scope_of docs/x.md bun.lock front/identityx-solid/b.ts)"

# several products
check "products: apis"           "apis"        "$(scope_of api/payssage/a.go api/identityx/b.go docs/x.md)"
check "products: websites + lib" "fronts"      "$(scope_of front/univents/a.ts front/payssage/b.ts lib/ts/ui-solid/i.ts)"
check "products: sdks"           "sdks"        "$(scope_of sdk/go/IdentityX/a.go sdk/ts/payssage/p.ts)"
check "products: api + website"  "root"        "$(scope_of api/payssage/a.go front/univents/b.ts)"
check "products are listed"      "payssage identityx " "$(products_of api/payssage/a.go docs/x.md front/identityx/b.ts api/payssage/c.go)"
check "api folder's own files"   "payssage "   "$(products_of api/payssage/a.go api/problems.yml)"

# shared code
check "lib-go"                   "lib-go"      "$(scope_of lib/go/errx/e.go go.work)"
check "lib-ts"                   "lib-ts"      "$(scope_of lib/ts/front-core/i.ts lib/ts/ui-solid/b.ts)"
check "lib go + ts"              "libs"        "$(scope_of lib/go/e.go lib/ts/ui-solid/b.ts)"
check "a product's command"      "wspr"        "$(scope_of cli/go/wspr/main.go api/wspr/a.go go.work)"
check "tools-go + infra"         "tools-go"    "$(scope_of tools/go/healthcheck/main.go justfile)"
check "tools-go + lib-go"        "root"        "$(scope_of tools/go/a.go lib/go/b.go)"
check "another site"             "trieoh-ui"   "$(scope_of front/trieoh/a.ts docs/x.md)"

# infra, portal, docs, workspace files
check "infra: .github + docs"    "infra"       "$(scope_of .github/workflows/deploy.yml docs/x.md)"
check "infra: compose"           "infra"       "$(scope_of compose.yml compose.dev.yml)"
check "infra: a script"          "infra"       "$(scope_of tools/patch-notes.py)"
check "e2e"                      "e2e"         "$(scope_of e2e/a.robot docs/x.md)"
check "e2e + infra"              "infra"       "$(scope_of e2e/a.robot justfile)"
check "portal + docs"            "portal-ui"   "$(scope_of front/portal/a.ts docs/x.md)"
check "docs + README + lock"     "docs"        "$(scope_of docs/adr/x.md README.md bun.lock)"
check "patch note + image"       "docs"        "$(scope_of docs/patch-notes/identityx.md assets/patch-notes/identityx/a.webp)"
check "workspace files"          "root"        "$(scope_of bun.lock go.work orval.config.ts .gitignore)"

t=$(targets_of go.work)
echo "$t" | grep -q '^go:api/payssage$'      && echo "ok   broad-go hits api"    || { echo "FAIL broad-go api"; fail=1; }
echo "$t" | grep -q '^go:lib/go$'            && echo "ok   broad-go hits lib/go" || { echo "FAIL broad-go lib/go"; fail=1; }
echo "$t" | grep -q '^ts:'                   && echo "FAIL broad-go leaked ts"   || echo "ok   broad-go has no ts"
echo "$t" | grep -q '^go:tools/go$'          && echo "ok   broad-go hits tools/go" || { echo "FAIL broad-go tools/go"; fail=1; }
want=$(ls -d api/*/ sdk/go/*/ cli/go/*/ lib/go tools/go | wc -l)
[ "$(echo "$t" | grep -c '^go:')" -eq "$want" ] && echo "ok   broad-go = every go member" || { echo "FAIL broad-go count: $(echo "$t"|grep -c '^go:')"; fail=1; }

t=$(targets_of bun.lock)
echo "$t" | grep -q '^ts:front/payssage$'    && echo "ok   broad-ts hits front"  || { echo "FAIL broad-ts front"; fail=1; }
echo "$t" | grep -q 'univents-solid'         && { echo "FAIL broad-ts hit univents-solid"; fail=1; } || echo "ok   broad-ts skips univents-solid"
echo "$t" | grep -q '^go:'                   && { echo "FAIL broad-ts leaked go"; fail=1; } || echo "ok   broad-ts has no go"

t=$(targets_of front/univents-solid/src/a.ts)
[ "$t" = "ts:front/univents-solid" ]         && echo "ok   solid direct target"  || { echo "FAIL solid: '$t'"; fail=1; }

# the portal builds pages from the spec files, so they check it too
for f in api/payssage/internal/features/intents/spec.yml api/payssage/problems.yml api/payssage/api-spec.yml api/problems.yml; do
    check "portal checked: $f" yes "$(targets_of "$f" | grep -qxF ts:front/portal && echo yes || echo no)"
done
check "retired IdentityX website skipped" no "$(targets_of front/identityx/src/a.ts api/identityx/problems.yml | grep -qxF ts:front/identityx && echo yes || echo no)"
check "portal not checked: Go code" no "$(targets_of api/payssage/x.go | grep -qxF ts:front/portal && echo yes || echo no)"

t=$(targets_of api/payssage/x.go lib/ts/ui-solid/y.ts front/univents-solid/z.ts)
echo "$t" | sort | tr '\n' ' '; echo
[ "$(echo "$t" | wc -l)" -eq 3 ]             && echo "ok   union targets"        || { echo "FAIL union: $t"; fail=1; }

check "valid: payssage"        "0" "$(engine_valid_scope payssage >/dev/null 2>&1; echo $?)"
check "valid: univents-ui"     "0" "$(engine_valid_scope univents-ui >/dev/null 2>&1; echo $?)"
check "valid: infra"           "0" "$(engine_valid_scope infra >/dev/null 2>&1; echo $?)"
check "invalid: univents-solid-ui" "1" "$(engine_valid_scope univents-solid-ui >/dev/null 2>&1; echo $?)"
check "invalid: nope"          "1" "$(engine_valid_scope nope >/dev/null 2>&1; echo $?)"
check "invalid: not-a-scope" "1" "$(engine_valid_scope not-a-scope >/dev/null 2>&1; echo $?)"

# scope list prints scope names, not paths (apis are bare names)
printf '%s\n' "$(engine_all_scopes)" | grep -q '^  api/' \
    && { echo "FAIL scope list leaks paths (api/…)"; fail=1; } \
    || echo "ok   scope list has no api/ paths"
printf '%s' "$(engine_all_scopes)" | grep -qx '  identityx' \
    && echo "ok   scope list shows bare api names" \
    || { echo "FAIL scope list missing bare 'identityx'"; fail=1; }

# the hooks, on real commits in a throwaway repo
repo="$ENGINE_TMP/repo"
hooks=$PWD/.husky
unset $(git rev-parse --local-env-vars)
mkdir -p "$repo/.husky" && cp -r "$hooks/lib" "$hooks/commit-msg" "$hooks/pre-push" "$repo/.husky/" && cd "$repo"
git init -q -b main && git config user.name t && git config user.email t@t && git config commit.gpgsign false
git config core.hooksPath "$repo/.git/hooks"
printf '#!/bin/sh\nexec sh .husky/commit-msg "$1"\n' >.git/hooks/commit-msg && chmod +x .git/hooks/commit-msg
touch_all() { for f in "$@"; do mkdir -p "$(dirname "$f")"; echo "$RANDOM$RANDOM" >>"$f"; git add "$f"; done; }
subject() { git log -1 --format=%s; }
touch_all api/identityx/a.go api/payssage/a.go front/identityx/a.ts docs/x.md
git add -A && git commit -qnm init && git update-ref refs/remotes/origin/main HEAD

touch_all api/payssage/a.go docs/x.md; git commit -qm 'feat: add x' >/dev/null
check "commit: scope filled in"  "feat(payssage): add x" "$(subject)"
touch_all api/payssage/a.go; git commit -qm 'fix(docs): y (again)' -m 'Body.' >/dev/null
check "commit: scope corrected"  "fix(payssage): y (again)" "$(subject)"
check "commit: body kept"        "Body." "$(git log -1 --format=%b | head -1)"
touch_all docs/x.md; git commit -q --amend -m 'fix: y' >/dev/null
check "amend: judged as a whole" "fix(payssage): y" "$(subject)"
GIT_EDITOR=true git commit -q --allow-empty --amend --no-edit >/dev/null
check "amend: message only"      "fix(payssage): y" "$(subject)"

touch_all api/identityx/a.go api/payssage/a.go lib/go/a.go docs/services/payssage/x.md docs/x.md
out=$(git commit -m "feat(payssage): it's here" 2>&1) && { echo "FAIL several products went through"; fail=1; }
check "split: wide scope offered" "1" "$(printf '%s\n' "$out" | grep -cF "git commit -m 'feat(apis): it'\\''s here'")"
check "split: one commit each"    "4" "$(printf '%s\n' "$out" | grep -cF "git commit -m 'feat: ...' -- ")"
check "split: docs go along"      "1" "$(printf '%s\n' "$out" | grep -cF -- '-- api/payssage docs/services/payssage')"
printf '%s\n' "$out" | grep -F "'feat: ...'" | sh >/dev/null 2>&1
check "split: the commands work"  "docs payssage identityx lib-go" "$(git log -4 --format=%s | sed -E 's/.*\((.*)\).*/\1/' | tr '\n' ' ' | sed 's/ $//')"
check "split: nothing left"       "" "$(git status --porcelain --untracked-files=no)"

touch_all api/identityx/a.go api/payssage/a.go; git commit -qm 'feat(apis): both' >/dev/null
check "several: wide scope typed" "feat(apis): both" "$(subject)"
git mv api/identityx/a.go api/payssage/moved.go
git commit -qm 'refactor: move' >/dev/null 2>&1 && { echo "FAIL a move between products named one"; fail=1; } || echo "ok   a move between products changes both"
git commit -qm 'refactor(apis): move' >/dev/null
git commit -q --allow-empty -m 'chore: x' >/dev/null 2>&1 && { echo "FAIL empty commit without a scope"; fail=1; } || echo "ok   an empty commit needs a scope"

zero=0000000000000000000000000000000000000000
push() { printf 'refs/heads/%s %s refs/heads/%s %s\n' "$1" "$(git rev-parse HEAD)" "$1" "$2" | sh .husky/pre-push 2>&1; }
push apis/feat/x $zero >/dev/null;                 check "push: right name"      "0" "$?"
check "push: rename suggested"  "1" "$(push root/feat/x $zero | grep -c 'git branch -m apis/feat/x && git push -u origin apis/feat/x')"
check "push: scope suggested"   "1" "$(push feat/x $zero | grep -c 'git branch -m apis/feat/x ')"
push root/feat/x $zero >/dev/null;                 check "push: wrong name"      "1" "$?"
push nope $zero >/dev/null;                        check "push: not a name"      "1" "$?"
push root/feat/x "$(git rev-parse HEAD)" >/dev/null; check "push: already remote" "0" "$?"
git reset -q --hard

# commit-msg: the message part is mandatory (empty/blank after the colon)
touch_all api/payssage/a.go
for bad in 'feat(payssage):' 'feat(payssage):   '; do
    printf '%s\n' "$bad" >"$ENGINE_TMP/msg"
    sh .husky/commit-msg "$ENGINE_TMP/msg" >/dev/null 2>&1 \
        && { echo "FAIL commit-msg accepted '$bad'"; fail=1; } \
        || echo "ok   commit-msg rejects '$bad'"
done

# description (body) is capped at 250 chars
printf 'feat(payssage): x\n\n' >"$ENGINE_TMP/msg"; head -c 249 /dev/zero | tr '\0' A >>"$ENGINE_TMP/msg"; printf '\n' >>"$ENGINE_TMP/msg"
sh .husky/commit-msg "$ENGINE_TMP/msg" >/dev/null 2>&1 \
    && echo "ok   commit-msg accepts 249-char description" \
    || { echo "FAIL commit-msg rejected 249-char description"; fail=1; }
printf 'feat(payssage): x\n\n' >"$ENGINE_TMP/msg"; head -c 251 /dev/zero | tr '\0' A >>"$ENGINE_TMP/msg"; printf '\n' >>"$ENGINE_TMP/msg"
sh .husky/commit-msg "$ENGINE_TMP/msg" >/dev/null 2>&1 \
    && { echo "FAIL commit-msg accepted 251-char description"; fail=1; } \
    || echo "ok   commit-msg rejects 251-char description"

exit $fail
