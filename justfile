set shell := ["bash", "-cu"]
# Every pinned tool version (and GO_VERSION, which compose passes to the
# Dockerfiles) comes from tools.versions — bump versions there only.
set dotenv-load
set dotenv-filename := "tools.versions"

# Every recipe is `just <command> [target]`, e.g. `just test identityx`.

# Every folder of api/ with an api-spec.yml is a backend (ADR-0025), so a new
# one needs no edits here.
services := `for spec in api/*/api-spec.yml; do basename "$(dirname "$spec")"; done | xargs`

# Keep clean container names (identityx, identityx-db, ...) in the main checkout
# (.git is a directory). In a linked git worktree (.git is a file), prefix them
# with the worktree directory name so worktrees never clash.
export CONTAINER_PREFIX := env("CONTAINER_PREFIX", `[ -f .git ] && printf '%s-' "$(basename "$PWD" | tr '[:upper:]' '[:lower:]' | sed 's/[^a-z0-9-]/-/g')" || true`)

# The ts CLI: the pinned release, or the local checkout a go.work.dev uses.
ts_run := if env("GOWORK", "") =~ 'go\.work\.dev$' { "go run github.com/TrieOH/ts/cmd/ts" } else { "go run github.com/TrieOH/ts/cmd/ts@v" + env("TS_VERSION") }

default:
    @just --list

# ── Dev stack ─────────────────────────────────────────────────────────────

# Start every database (migrated) and the whole compose stack.
up:
    #!/usr/bin/env bash
    set -euo pipefail
    for svc in {{services}}; do just db "$svc"; done
    docker compose up --remove-orphans

down:
    docker compose down

ps:
    docker ps

# Run one backend in compose, with the backends it calls in the background.
run SVC:
    #!/usr/bin/env bash
    set -euo pipefail
    case " {{services}} " in
      *" {{SVC}} "*) ;;
      *) echo "unknown service: {{SVC}} (use one of: {{services}})" >&2; exit 2 ;;
    esac
    # A backend with the auth part calls IdentityX; univents also calls Payssage.
    deps=""
    if [ "{{SVC}}" != identityx ] && grep -rq 'identityx\.Module(' "api/{{SVC}}/cmd"; then deps="identityx"; fi
    if [ "{{SVC}}" = univents ]; then deps="$deps payssage"; fi
    for svc in $deps {{SVC}}; do just db "$svc"; done
    for svc in $deps; do docker compose up --build --remove-orphans --detach "$svc"; done
    docker compose up --build --remove-orphans "{{SVC}}"

# Like `run`, but the backend gets its settings and secrets from the local
# WSPR (compose.wspr.yml). Its own .env is still there for its database.
#
# Run one backend with its secrets from WSPR (api/wspr/README.md).
run-with-wspr SVC:
    #!/usr/bin/env bash
    set -euo pipefail
    grep -q "^  {{SVC}}:" compose.wspr.yml || { echo "{{SVC}} isn't set up for WSPR yet: compose.wspr.yml has no {{SVC}}" >&2; exit 2; }
    [ -f "api/{{SVC}}/.wspr.env" ] || { echo "api/{{SVC}}/.wspr.env is missing: put the service's WSPR_KEY=... in it (api/wspr/README.md)" >&2; exit 2; }
    just db wspr
    docker compose up --build --detach --wait wspr
    COMPOSE_FILE=compose.yml:compose.wspr.yml just run "{{SVC}}"

# Start one backend's database (compose's <svc>-db, and <svc>-pooler when
# there is one), then migrate it. A backend without the db part (no db/) has
# nothing to start.
db SVC:
    #!/usr/bin/env bash
    set -euo pipefail
    case " {{services}} " in
      *" {{SVC}} "*) ;;
      *) echo "unknown service: {{SVC}} (use one of: {{services}})" >&2; exit 2 ;;
    esac
    [ -d "api/{{SVC}}/db" ] || exit 0
    grep -q "^  {{SVC}}-db:" compose.yml || { echo "compose.yml has no {{SVC}}-db service" >&2; exit 2; }
    containers="{{SVC}}-db"
    if grep -q "^  {{SVC}}-pooler:" compose.yml; then containers="$containers {{SVC}}-pooler"; fi
    [ -f "api/{{SVC}}/.env" ] || { echo "api/{{SVC}}/.env is missing: cp api/{{SVC}}/.example.env api/{{SVC}}/.env and fill it in" >&2; exit 2; }
    docker compose up --detach --wait $containers
    just migrate "{{SVC}}" up

# Goose takes advisory locks, which need a session, not a transaction-mode
# pooler, hence the direct (unpooled) endpoint. Credentials come from
# api/<svc>/.env (<PREFIX>_POSTGRES_*). The host and port are, in order:
# <PREFIX>_DB_HOST/PORT (point the helper at another database, e.g. an
# isolated test one), <PREFIX>_POSTGRES_DIRECT_HOST/PORT, then the local
# compose database (the host port compose.yml maps for <svc>-db). The
# prefix is the one .example.env uses for <PREFIX>_POSTGRES_USER.
#
# Migrate one backend outside the API process: up | status.
migrate SVC ACTION="up":
    #!/usr/bin/env bash
    set -euo pipefail
    case " {{services}} " in
      *" {{SVC}} "*) ;;
      *) echo "unknown service: {{SVC}} (use one of: {{services}})" >&2; exit 2 ;;
    esac
    case "{{ACTION}}" in
      up|status) ;;
      *) echo "unsupported goose action: {{ACTION}} (use up or status)" >&2; exit 2 ;;
    esac
    shopt -s nullglob
    migrations=("api/{{SVC}}/db/migrations"/*.sql)
    if [ ${#migrations[@]} -eq 0 ]; then
      echo "no migrations in api/{{SVC}}/db/migrations yet"
      exit 0
    fi
    [ -f "api/{{SVC}}/.env" ] || { echo "api/{{SVC}}/.env is missing: cp api/{{SVC}}/.example.env api/{{SVC}}/.env and fill it in" >&2; exit 2; }
    prefix=$(grep -oE '^[A-Z0-9]+_POSTGRES_USER=' "api/{{SVC}}/.example.env" | head -1 | sed 's/_POSTGRES_USER=$//')
    [ -n "$prefix" ] || { echo "api/{{SVC}}/.example.env has no <PREFIX>_POSTGRES_USER" >&2; exit 2; }
    local_port=$(awk -v svc="  {{SVC}}-db:" '$0 == svc { f = 1; next } f && /^  [^ ]/ { exit } f && match($0, /[0-9]+:5432"/) { print substr($0, RSTART, RLENGTH - 6); exit }' compose.yml)
    set -a
    source "api/{{SVC}}/.env"
    set +a
    var() { local name="${prefix}_$1"; printf '%s' "${!name:-}"; }
    db_host="$(var DB_HOST)"; db_host="${db_host:-$(var POSTGRES_DIRECT_HOST)}"; db_host="${db_host:-localhost}"
    db_port="$(var DB_PORT)"; db_port="${db_port:-$(var POSTGRES_DIRECT_PORT)}"; db_port="${db_port:-$local_port}"
    [ -n "$db_port" ] || { echo "no port for {{SVC}}'s database: map one for {{SVC}}-db in compose.yml, or set ${prefix}_DB_PORT" >&2; exit 2; }
    db_name="$(var DB_NAME)"; db_name="${db_name:-$(var POSTGRES_DB)}"
    export PGPASSWORD="$(var POSTGRES_PASSWORD)"
    dsn="host=$db_host port=$db_port user=$(var POSTGRES_USER) dbname=$db_name sslmode=$(var POSTGRES_SSLMODE) channel_binding=$(var POSTGRES_CHANNEL_BINDING)"
    go run github.com/pressly/goose/v3/cmd/goose@v$GOOSE_VERSION -dir "api/{{SVC}}/db/migrations" postgres "$dsn" "{{ACTION}}"

# ── Code generation ───────────────────────────────────────────────────────

# `ts gen` per backend (ADR-0025): sqlc, the bundled spec, the problems
# package, the oapi-codegen bindings (internal/openapi) and the Worker's
# route list (cloudflare/src/routes.ts, committed: each API's deploy job has
# no Go); then the orval TS clients (see gen-ts) and the Workers' env types.
#
# Generate code for the given backends (default: all).
gen +SERVICES=services:
    #!/usr/bin/env bash
    set -euo pipefail
    dirs=()
    for svc in {{SERVICES}}; do
      case " {{services}} " in
        *" $svc "*) ;;
        *) echo "unknown service: $svc (use any of: {{services}})" >&2; exit 2 ;;
      esac
      dirs+=("api/$svc")
    done
    {{ts_run}} gen "${dirs[@]}"
    just gen-ts
    just gen-cf

# The fronts import these clients; they are not committed, so run this after
# cloning and whenever an api-spec.yml, a problems.yml or a feature's
# spec.yml changes. orval reads the bundled specs and always regenerates all
# four.
#
# Generate the orval TS clients (lib/ts/<svc>/client).
gen-ts:
    #!/usr/bin/env bash
    set -euo pipefail
    dirs=()
    for svc in {{services}}; do dirs+=("api/$svc"); done
    {{ts_run}} gen --spec-only "${dirs[@]}"
    bun --bun run orval

# Built only from each wrangler.jsonc (vars, bindings, `secrets.required`) and
# the pinned wrangler, never from a local .env, so every machine gets the same
# file. Not committed: run after cloning and whenever a wrangler.jsonc or the
# wrangler pin changes. Pages sites (`pages_build_output_dir`) are static, have
# no Env to type and no wrangler dependency, so they are skipped.
#
# Generate the Workers types (worker-configuration.d.ts) for every Worker.
gen-cf:
    #!/usr/bin/env bash
    set -euo pipefail
    for cfg in front/*/wrangler.jsonc api/*/cloudflare/wrangler.jsonc; do
      grep -q '"pages_build_output_dir"' "$cfg" && continue
      dir=$(dirname "$cfg")
      echo "==> $dir"
      (cd "$dir" && bun x wrangler types --strict-vars=false) >/dev/null
    done

# ── Checks ────────────────────────────────────────────────────────────────

# Fast lane: -short skips the testcontainers tests, as CI and the
# pre-commit hook do. Target: a backend, lib, sdk, tools, or nothing for all.
#
# Go tests (fast lane).
test TARGET="":
    #!/usr/bin/env bash
    set -euo pipefail
    pkgs="$(just _go-pkgs "{{TARGET}}")"
    gotestsum --format testdox --format-hide-empty-pkg -- -short $pkgs

# Go tests including integration tests, against the shared test database
# (started or reused by tools/test-db.sh; needs Docker).
test-all TARGET="":
    #!/usr/bin/env bash
    set -euo pipefail
    pkgs="$(just _go-pkgs "{{TARGET}}")"
    export TEST_DATABASE_URL="${TEST_DATABASE_URL:-$(tools/test-db.sh)}"
    gotestsum --format testdox --format-hide-empty-pkg -- -count=1 $pkgs

# Run the ts CLI (github.com/TrieOH/ts) at TS_VERSION, in the folder you call
# it from: `just ts add feature labels` inside api/informd, `just ts gen
# api/informd` at the root. Arguments pass through as given, spaces included.
# With GOWORK pointing at a go.work.dev that uses a local ts checkout, it
# runs that checkout instead (docs/backend/libraries.mdx).
[no-cd]
[positional-arguments]
ts *ARGS:
    {{ts_run}} "$@"

# Start (or reuse) the shared test database and print its URL. Export it as
# TEST_DATABASE_URL to run integration tests with plain `go test`; `down`
# removes it.
test-db ACTION="":
    tools/test-db.sh {{ACTION}}

# golangci-lint. Target: a backend, lib, sdk, tools, or nothing for all.
lint TARGET="":
    #!/usr/bin/env bash
    set -euo pipefail
    pkgs="$(just _go-pkgs "{{TARGET}}")"
    golangci-lint run $pkgs

# The Go package patterns for a target.
[private]
_go-pkgs TARGET="":
    #!/usr/bin/env bash
    set -euo pipefail
    case "{{TARGET}}" in
      "") pkgs=""
          for svc in {{services}}; do pkgs="$pkgs ./api/$svc/..."; done
          echo "${pkgs# } ./lib/go/... ./sdk/go/IdentityX/... ./sdk/go/Payssage/... ./tools/go/... ./cli/go/wspr/..." ;;
      lib) echo "./lib/go/..." ;;
      sdk) echo "./sdk/go/IdentityX/... ./sdk/go/Payssage/..." ;;
      tools) echo "./tools/go/..." ;;
      cli) echo "./cli/go/wspr/..." ;;
      *)  if [ -f "api/{{TARGET}}/api-spec.yml" ]; then echo "./api/{{TARGET}}/..."; exit 0; fi
          echo "unknown target: {{TARGET}} (use one of: {{services}} lib sdk tools cli)" >&2; exit 2 ;;
    esac

# ── End-to-end tests (Robot Framework, e2e/) ──────────────────────────────
#
# Every e2e recipe takes a TARGET, then flags, then anything robot accepts:
#
#   all (default)     every suite, API and browser
#   api               every API-only suite (tag `api`), across services
#   ui                every browser suite (tag `ui`), across services
#   identityx         one service; identityx/api, identityx/ui, or any
#                     path under e2e/suites (a single .robot file too)
#
#   --headless        no browser window (also forced when there is no
#                     display, or with E2E_HEADLESS=1). Browsers are visible
#                     by default so you can watch them.
#   --slow            250ms between browser actions, to follow along by eye
#
#   just e2e                                    everything, browser visible
#   just e2e api                                no browser at all
#   just e2e ui --headless                      browser suites, no window
#   just e2e-run identityx/ui --slow -t "*password*"

# Compose project thetree-e2e: IdentityX on :18080, mailpit on :18025, the
# IdentityX front on :13001. Fresh tmpfs database and throwaway secrets every
# time; never touches the dev stack.
#
# Start the isolated e2e stack (--no-front: API and mailpit only).
e2e-up *FLAGS:
    #!/usr/bin/env bash
    set -euo pipefail
    mkdir -p e2e/results e2e/.run
    export E2E_POSTGRES_PASSWORD="$(openssl rand -hex 16)"
    export E2E_ENCRYPTION_KEY="$(openssl rand -hex 32)"
    export E2E_HMAC_SECRET="$(openssl rand -hex 32)"
    compose="docker compose -f e2e/compose.yml"
    $compose up --detach --wait identityx-db mailpit
    dsn="host=localhost port=15432 user=identityx dbname=identityx sslmode=disable"
    PGPASSWORD="$E2E_POSTGRES_PASSWORD" go run github.com/pressly/goose/v3/cmd/goose@v$GOOSE_VERSION \
        -dir api/identityx/db/migrations postgres "$dsn" up
    $compose up --build --detach --wait identityx
    case " {{FLAGS}} " in *" --no-front "*) echo "e2e stack up (no front)"; exit 0 ;; esac
    # The front runs on the host (vite + workerd), pointed at the e2e API.
    # CLOUDFLARE_INCLUDE_PROCESS_ENV hands these vars to the worker too.
    VITE_API_URL=http://localhost:18080 \
    VITE_PUBLIC_POSTHOG_HOST=https://us.i.posthog.com \
    VITE_PUBLIC_POSTHOG_KEY=phc_e2e \
    AUTH_SESSION_PASSWORD="$(openssl rand -hex 32)" \
    CLOUDFLARE_INCLUDE_PROCESS_ENV=true \
    setsid nohup bash -c 'cd front/identityx && exec bun --bun x vite dev --port 13001 --strictPort' \
        >e2e/results/identityx-front.log 2>&1 &
    echo $! >e2e/.run/identityx-front.pid
    for _ in $(seq 1 60); do
      curl -sf -o /dev/null http://localhost:13001/auth && { echo "e2e stack up"; exit 0; }
      sleep 1
    done
    echo "IdentityX front did not come up — see e2e/results/identityx-front.log" >&2
    exit 1

# Stop the e2e stack and drop its data.
e2e-down:
    #!/usr/bin/env bash
    set -uo pipefail
    if [ -f e2e/.run/identityx-front.pid ]; then
      # setsid made the front its own process group: take vite and workerd down together.
      kill -- -"$(cat e2e/.run/identityx-front.pid)" 2>/dev/null
      rm -f e2e/.run/identityx-front.pid
    fi
    export E2E_POSTGRES_PASSWORD=x E2E_ENCRYPTION_KEY=x E2E_HMAC_SECRET=x
    # e2e runs without DEBUG_MODE, so an answered problem its operation's
    # x-problems doesn't list only warns: list them before the logs go.
    unlisted="$(docker compose -f e2e/compose.yml logs --no-color 2>/dev/null \
        | grep -oE "[A-Za-z]+ answered problem [a-z0-9-]+, which its x-problems doesn't list" | sort | uniq -c)"
    if [ -n "$unlisted" ]; then
      echo "Problems missing from their operation's x-problems (api/<svc>/api-spec.yml):" >&2
      echo "$unlisted" >&2
    fi
    docker compose -f e2e/compose.yml down --volumes --remove-orphans

# Run Robot suites against a running e2e stack (`just e2e-up` first).
[positional-arguments]
e2e-run TARGET="all" *ARGS:
    #!/usr/bin/env bash
    set -euo pipefail
    shift || true
    headless="${E2E_HEADLESS:-}"
    if [ -z "${DISPLAY:-}" ] && [ -z "${WAYLAND_DISPLAY:-}" ]; then headless=1; fi
    robot_args=()
    for arg in "$@"; do
      case "$arg" in
        --headless) headless=1 ;;
        --slow)     robot_args+=(--variable SLOW_MO:250ms) ;;
        *)          robot_args+=("$arg") ;;
      esac
    done
    [ -n "$headless" ] && robot_args+=(--variable HEADLESS:True)
    case "{{TARGET}}" in
      all) ;;
      api|ui) robot_args+=(--include "{{TARGET}}") ;;
      *)
        target="{{TARGET}}"; target="${target%/}"
        [ -e "e2e/suites/$target" ] || { echo "no such e2e target: $target (use all, api, ui or a path under e2e/suites)" >&2; exit 2; }
        # Robot runs a directory's __init__.robot (sessions, browser) only
        # when it parses that directory, so always start at suites/ and pick
        # the subtree by suite name: "identityx/api/03__sessions.robot" →
        # "Suites.identityx.api.sessions" (Robot drops the NN__ prefix).
        name="Suites.$(printf '%s' "$target" | sed -E 's/\.robot$//; s#(^|/)[0-9]+__#\1#g; s#/#.#g')"
        robot_args+=(--suite "$name") ;;
    esac
    just e2e/init
    cd e2e
    uv run robot --outputdir results "${robot_args[@]}" suites

# Up → run → down in one go: the whole e2e lane. API-only targets skip the front.
[positional-arguments]
e2e TARGET="all" *ARGS:
    #!/usr/bin/env bash
    set -uo pipefail
    up_flags=""
    case "{{TARGET}}" in api|*/api|*/api/*) up_flags="--no-front" ;; esac
    just e2e-up $up_flags || { just e2e-down; exit 1; }
    just e2e-run "$@"; status=$?
    just e2e-down
    exit $status

# ── Tooling ───────────────────────────────────────────────────────────────

# Pinned in tools.versions, the same versions CI uses. go install puts binaries in
# $(go env GOPATH)/bin and trivy goes to ~/.local/bin — if `just test` /
# `just lint` / the pre-commit gitleaks scan report "command not found", add
# them to PATH:
#
#   export PATH="$(go env GOPATH)/bin:$HOME/.local/bin:$PATH"
#
# Install the dev tools: sqlc, golangci-lint, gotestsum, gitleaks, trivy.
setup:
    #!/usr/bin/env bash
    set -euo pipefail
    go install github.com/sqlc-dev/sqlc/cmd/sqlc@v$SQLC_VERSION
    go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$GOLANGCI_LINT_VERSION
    go install gotest.tools/gotestsum@v$GOTESTSUM_VERSION
    go install golang.org/x/vuln/cmd/govulncheck@v$GOVULNCHECK_VERSION
    go install github.com/zricethezav/gitleaks/v8@v$GITLEAKS_VERSION
    curl -sfL https://raw.githubusercontent.com/aquasecurity/trivy/v$TRIVY_VERSION/contrib/install.sh \
        | sh -s -- -b "$HOME/.local/bin" "v$TRIVY_VERSION"
    echo "installed into $(go env GOPATH)/bin and $HOME/.local/bin"
    echo 'add to PATH if needed:  export PATH="$(go env GOPATH)/bin:$HOME/.local/bin:$PATH"'

# Update every Go module in the workspace to the latest dependencies.
goup:
    #!/usr/bin/env bash
    set -euo pipefail
    for f in $(find . -name go.mod -not -path "*/node_modules/*" -not -path "*/vendor/*"); do
      dir=$(dirname "$f")
      echo "==> updating $dir"
      (cd "$dir" && go get -u ./... && go mod tidy)
    done
    # sync go.work.sum
    go work sync

# Count lines of hand-written code: tracked files only (so gitignored codegen
# never shows up), minus lockfiles, generated route trees, vendored shadcn,
# static assets, docs and agent config. Extra args go to cloc, e.g. `--by-file`.
loc *ARGS:
    cloc --vcs=git --quiet \
        --exclude-dir=docs,.agents,.github,.husky,patches,public,shadcn,stories,testdata \
        --not-match-f='(\.gen\.ts|bun\.lock|go\.work\.sum)$' \
        --exclude-lang=Markdown,JSON,SVG,Text,diff \
        {{ARGS}}
