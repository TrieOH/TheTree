# engine.sh — the diff∩scope engine shared by commit-msg, pre-commit and pre-push.
#
# Principles (plan §3.7):
#   - Dumb: recompute everything from the raw diff, every time. Zero trust in
#     the stated scope. No caching, no cleverness. CI never uses this (deploy.yml
#     routes by tag prefix alone).
#   - Scopes are DISCOVERED from the repo layout — a new api/front/lib/sdk is a
#     valid scope with zero edits here.
#   - Naming = the most important thing changed (lib/scope.awk).
#   - Checks = actual per-member diffs ∩ scope, never the scope's size.
#
# Sourcing contract (hooks do this before sourcing):
#   ENGINE_TMP=$(mktemp -d "${TMPDIR:-/tmp}/thetree-hooks.XXXXXX")
#   trap 'rm -rf "$ENGINE_TMP"' EXIT
#   . "$(dirname "$0")/lib/engine.sh"

# --- naming scope -----------------------------------------------------------
#
# lib/scope.awk has the rule: the most important thing changed names the change.

# engine_changed [git diff arguments]
#   Prints the changed files. A file moved between two products counts for
#   both, so renames are shown as a delete and an add.
engine_changed() {
    git -c core.quotePath=off diff --name-only --no-renames "$@"
}

engine_scope_awk() {
    products=
    for d in api/*/; do [ -d "$d" ] && products="$products $(basename "$d")"; done
    awk -v mode="$1" -v products="$products" -f .husky/lib/scope.awk "$2"
}

# engine_scope LISTFILE     Prints the scope of the files in LISTFILE.
# engine_products LISTFILE  Prints the products they change, one per line.
# engine_split LISTFILE     Prints one commit per product (see scope.awk).
engine_scope() { engine_scope_awk scope "$1"; }
engine_products() { engine_scope_awk products "$1"; }
engine_split() { engine_scope_awk split "$1"; }

# --- check targets (diff ∩ scope, never scope size) -------------------------
#
# engine_targets LISTFILE
#   Prints the members that have runnable checks for the given diff:
#     go:<dir>   — golangci-lint + gotestsum -short
#     ts:<dir>   — package.json scripts (check/tsc|typecheck/test) run if present
#
#   The broad escape hatch (plan §3.7): a workspace-level file can break any
#   module it affects, so it fans out — but by what it can actually break:
#     root-go → all Go members · root-ts → all root-workspace TS members.
#   (front/univents-solid has its own lockfile/workspace — root lock files
#   don't affect it, so it only checks when directly changed.)
engine_targets() {
    list=$1
    : >"$ENGINE_TMP/targets"

    add_target() {
        # the retired IdentityX website uses API routes that are gone, so its
        # checks can't pass; front/identityx-solid replaced it
        [ "$1" = ts:front/identityx ] && return 0
        grep -qxF "$1" "$ENGINE_TMP/targets" || printf '%s\n' "$1" >>"$ENGINE_TMP/targets"
    }

    if grep -Eqx 'go\.work|go\.work\.sum|\.golangci\.yml' "$list"; then   # root-go
        for d in api/*/; do [ -d "$d" ] && add_target "go:${d%/}"; done
        [ -d lib/go ] && add_target "go:lib/go"
        for d in sdk/go/*/; do [ -d "$d" ] && add_target "go:${d%/}"; done
        [ -d tools/go ] && add_target "go:tools/go"
        for d in cli/go/*/; do [ -d "$d" ] && add_target "go:${d%/}"; done
    fi
    if grep -Eq '^(bun\.lock|bunfig\.toml|package\.json|patches/.*)$' "$list"; then   # root-ts
        for d in front/*/; do
            d=${d%/}
            [ -d "$d" ] || continue
            case "$d" in front/univents-solid) continue ;; esac   # independent workspace
            add_target "ts:$d"
        done
        for d in lib/ts/*/; do [ -d "$d" ] && add_target "ts:${d%/}"; done
        for d in sdk/ts/*/; do [ -d "$d" ] && add_target "ts:${d%/}"; done
    fi

    while IFS= read -r f; do
        [ -n "$f" ] || continue
        case "$f" in
            api/*/api-spec.yml|api/*/problems.yml|api/*/internal/features/*/spec.yml)
                # the spec (with its problems and features' spec.yml) also
                # feeds the orval TS client: check it and every front that
                # imports it (@trieoh/<svc>-api)
                rest=${f#api/}; name=${rest%%/*}
                [ -d "api/$name" ] && add_target "go:api/$name"
                [ -d "lib/ts/$name" ] && add_target "ts:lib/ts/$name"
                for d in front/*/; do
                    grep -q "\"@trieoh/$name-api\"" "${d}package.json" 2>/dev/null \
                        && add_target "ts:${d%/}"
                done
                # the portal builds its error and API pages from these files
                add_target "ts:front/portal" ;;
            api/problems.yml) add_target "ts:front/portal" ;;
            api/*/cloudflare/*)
                # the Worker fronting the container is TS, not Go
                rest=${f#api/}; name=${rest%%/*}
                [ -d "api/$name/cloudflare" ] && add_target "ts:api/$name/cloudflare" ;;
            api/*)
                rest=${f#api/}; name=${rest%%/*}
                [ -d "api/$name" ] && add_target "go:api/$name" ;;
            lib/go/*) [ -d lib/go ] && add_target "go:lib/go" ;;
            tools/go/*) [ -d tools/go ] && add_target "go:tools/go" ;;
            cli/go/*)
                rest=${f#cli/go/}; name=${rest%%/*}
                [ -d "cli/go/$name" ] && add_target "go:cli/go/$name"
                # its backend has the end-to-end tests, and may share code
                [ -d "api/$name" ] && add_target "go:api/$name" ;;
            sdk/go/*)
                rest=${f#sdk/go/}; name=${rest%%/*}
                [ -d "sdk/go/$name" ] && add_target "go:sdk/go/$name" ;;
            front/*)
                rest=${f#front/}; name=${rest%%/*}
                [ -d "front/$name" ] && add_target "ts:front/$name" ;;
            lib/ts/*)
                rest=${f#lib/ts/}; name=${rest%%/*}
                [ -d "lib/ts/$name" ] && add_target "ts:lib/ts/$name" ;;
            sdk/ts/*)
                rest=${f#sdk/ts/}; name=${rest%%/*}
                [ -d "sdk/ts/$name" ] && add_target "ts:sdk/ts/$name" ;;
        esac
    done <"$list"

    cat "$ENGINE_TMP/targets"
}

# --- scope validation -------------------------------------------------------
#
# engine_all_scopes
#   Prints every scope a change can get, one per line.
engine_all_scopes() {
    {
        printf '  %s\n' root docs infra e2e apis fronts sdks libs lib-go lib-ts tools-go
        for d in api/*/; do [ -d "$d" ] && printf '  %s\n' "$(basename "$d")"; done
        for d in front/*/; do [ -d "$d" ] && printf '  %s-ui\n' "$(basename "$d" -solid)"; done
    } | sort -u
}

# engine_valid_scope SCOPE
#   Exit 0 if SCOPE is one of them.
engine_valid_scope() {
    engine_all_scopes | grep -qxF "  $1"
}
