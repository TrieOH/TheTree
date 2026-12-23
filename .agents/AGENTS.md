# TheTree / TrieOH — Agent Guide

> Last updated 2026-12-21. Hand-curated; update as the project evolves.

TheTree is the monorepo for **TrieOH**, holding five Go backends, their web apps (React and SolidJS 2.x), shared libraries/SDKs, and the release pipeline. Production backends run on **Cloudflare Containers** behind Workers (`api/<svc>/cloudflare/`); front-ends deploy to **Cloudflare Workers** or **Cloudflare Pages**. Local dev runs via Docker Compose (`compose.yml`) and `just`.

## Releases & Tags

**Pushing a tag deploys to production.** Tags trigger `.github/workflows/deploy.yml`, which runs the full release gate and ships directly to prod (branch pushes to `main` run zero CI):

- `<backend>/v1.2.3` — Go backend → GHCR → Cloudflare Container
- `<app>-ui/v1.2.3` — Web app → Cloudflare Worker
- `pages/<dir>/v1.2.3` — Static site → Cloudflare Pages
- `<sdk>-sdk-ts/v1.2.3` — TS SDK checks (npm publish is manual)
- `...-hotfix.N` — Express lane (compile + unit tests only; follow up with a normal release)

Guidelines for agents:
- Create and push release tags **only when explicitly asked** by the user — never tag speculatively or as part of unrelated work.
- Push tags **one at a time** (`git push origin <tag>`): pushing multiple tags in a single `git push` command prevents GitHub Actions from triggering `push` workflows.
- Rollbacks use `wrangler versions deploy --version-id <previous>` from `api/<svc>/cloudflare` or `front/<app>`.

## Repository Layout

| Directory | Language | Purpose |
| --- | --- | --- |
| `api/` | Go | Five backends (`identityx`, `payssage`, `informd`, `univents`, `wspr`) + shared `problems.yml` |
| `front/` | TypeScript | Web apps (React + TanStack Start and SolidJS 2.x + TanStack Solid Router), dev portal, shared UI packages |
| `lib/go/` | Go | Shared Go packages (`apikeys`, `crypto`, `jsonschema`, `oauth`, `objectstorage`) |
| `lib/ts/` | TypeScript | Shared TS packages (orval-generated API clients, UI kits, front-core) |
| `sdk/go/`, `sdk/ts/` | Go / TS | Public SDKs for IdentityX and Payssage |
| `docs/` | Markdown | ADRs (`docs/adr/`), onboarding/backend docs, agent conventions (`docs/agents/`) |
| `e2e/` | Robot Framework | End-to-end API and browser test suites |
| `tools/` | Go / JS / Shell | Repo scripts (`check-package-boundaries.mjs`, `test-db.sh`) and internal Go tooling |

## Backends (Go 1.27 + `github.com/TrieOH/ts`)

All five backends are built on the external `github.com/TrieOH/ts` kit (`ts/kit/backend`, `ts/kit/httpserver`) and scaffolded/generated via `just ts` (pinned in `tools.versions`).

Consistent layout per `api/<svc>/`:
- `cmd/` — entry point
- `api-spec.yml`, `problems.yml` — OpenAPI root spec and RFC 9457 problem declarations
- `db/` — goose migrations + sqlc queries
- `errs/`, `models/`, `ports/` — named domain errors, domain types, adapter interfaces
- `internal/features/<name>/` — vertical feature slices (`spec.yml`, `handlers.go`, `repo.go`, `operations.go`)
- `internal/` — `app`, `authz`, `cachetags`, `config`, `jobs`, `openapi`, `problems`, `sqlc`, `testrepos`
- `cloudflare/` — Worker gateway, `wrangler.jsonc` (public `vars` + `secrets.required`), and committed `src/routes.ts`

Generated files (sqlc, bundled `api-spec.gen.yml`, `internal/openapi`, `internal/problems`, orval TS clients, `worker-configuration.d.ts`) are gitignored. Run `just gen` after changing a spec, `problems.yml`, or SQL queries.

### The Five Backends
- **IdentityX** (`api/identityx`) — Auth & identity: actors (person/service/machine), organizations, projects, profiles & profile schemas, API keys, OAuth providers, JWT/JWKS, signing keys, action tokens, background jobs.
- **Payssage** (`api/payssage`) — Payment orchestration: wallets, collectors, sellers (MercadoPago OAuth), intents, tenant webhook endpoints & deliveries (with redrive/dead-letter jobs).
- **Informd** (`api/informd`) — Forms & responses: multi-tenant namespaces, step/field form definitions, API keys. No background jobs.
- **Univents** (`api/univents`) — Events: events → editions → programs, check-in, tickets/products/purchases (via Payssage), donations, badges, certificates, signature requests, object storage, background jobs (expiry, gift emails, certificates).
- **WSPR** (`api/wspr`) — Self-hosted secret manager (ADR-0028). `cmd/wspr-server` is the API. The `wspr` command is its own module in `cli/go/wspr` (`trieoh.com/wspr`), which must never import `pgx` or the kit; the server uses its `servicekey` package. It has its own auth and boots without IdentityX.

## Front-End Apps

The monorepo has both **React 19 + TanStack Start** apps and **SolidJS 2.x + TanStack Solid Router** apps (all styled with Tailwind CSS v4 and deployed to Cloudflare):

- **React apps**: `front/identityx` (:3001), `front/univents` (legacy, :3002), `front/payssage` (:3003), `front/informd` (:3004)
- **SolidJS 2.x apps & packages**: `front/portal` (dev portal), `front/univents-solid`, `front/identityx-solid`, `front/trieoh`, `front/trieoh-components`, `front/trieoh-style-guide`

Important front-end rules:
- **SolidJS 2.x apps**: Read `front/portal/AGENTS.md` or `front/univents-solid/AGENTS.md` before editing Solid code — Solid is not React and ships versioned diagnostic skills in `node_modules`.
- **Package boundaries**: TS package names encode their framework (`-react`, `-solid`, or no suffix for framework-agnostic). `bun check:boundaries` fails on cross-framework imports.

## Go 1.27 Language Features in Use

The Go workspace runs Go 1.27 (pinned in `tools.versions`). Do not flag these as errors:
- **`new(EXPR)`** — `new("logout")` returns a `*string` initialized to `"logout"`.
- **Promoted fields in composite literals** — embedded struct fields can be set directly in a composite literal (enforced by golangci-lint's `modernize` / `embedlit`).

## Everyday Commands

Run `just` with no arguments to list all recipes. Key commands:
- `just setup` — install pinned Go/security tools from `tools.versions`
- `just run <svc>` — run one backend in Compose with its database (migrated) and what it needs. Informd takes its settings from the terminal first, so `wspr run -- just run informd` works; a new setting goes in its list in `compose.yml`
- `just down` — stop the Compose stack
- `just db <svc>` / `just migrate <svc> [up|status]` — start/migrate a backend's DB
- `just gen [svcs]` — run `ts gen`, `just gen-ts` (orval clients), and `just gen-cf` (Wrangler types)
- `just ts <args...>` — run the pinned `TrieOH/ts` CLI in the current directory
- `just test [target]` / `just test-all [target]` — Go unit tests (`-short`) / full integration tests (target: backend name, `lib`, `sdk`, `tools`, or empty for all)
- `just lint [target]` — `golangci-lint`
- `just e2e [target]` — Robot Framework e2e suites (`all`, `api`, `ui`, or path under `e2e/suites`)
- `bun run --filter <pkg> <script>` / `bun tsc` / `bun check:boundaries` — front-end workspace scripts (run from the root, so bunfig.toml puts them on Bun)

## Testing

Go tests use Mockio (`github.com/ovechkin-dm/mockio/v2`) for test doubles. Don't hand-write fakes, stubs, spies or in-memory repos for a port, not even a one-method one.

- Unit tests mock every port: `mock.Mock[ports.X](ctrl)`, `mock.When(...).ThenReturn/ThenAnswer`, `mock.Verify`, `mock.Captor`. `api/identityx/internal/features/authn/register_tos_test.go` is a good one to copy.
- Mockio answers with the first stub that matches. Register specific stubs before catch-alls, or give the catch-all a `mock.CreateMatcher` that skips the seeded values (see `api/univents/internal/features/checkouts/seams_test.go`).
- Tests that need a real database (`_integration_test.go`, `_db_test.go`) use the real repos via `lib/go/testdb` and `internal/testrepos`, and Mockio for the other seams.
- Calls to an outside HTTP API go to an `httptest.Server`, never a hand-written `http.RoundTripper` (see `api/payssage/internal/providers/mercado_pago_provider/mp_server_test.go`).
- Exceptions: the lifecycle oracle tests in IdentityX's `internal/keys` and `internal/tokens` keep their model store on purpose, and the pgx query counters in perf tests aren't test doubles.

## Commits & Hooks

Local git hooks in `.husky/` are the primary gate (since pushes to `main` run no CI). Never bypass them with `--no-verify`:
- Commit format: `<type>: <summary>`. The hook adds the scope from the staged files, or corrects a wrong one. A commit that changes several products stops: prefer the split commands it prints, and type the wide scope it offers only when the change makes no sense in parts.
- Branch format: `<scope>/<action>/<name>` (e.g. `payssage/feat/invoices`). The hook checks it on the first push and prints the rename command.
- Pre-commit runs gitleaks secret scanning plus lint and tests for changed areas.

## Domain Docs, Issues & Skills

- **Domain glossary & ADRs**: Read `CONTEXT.md` (canonical vocabulary) and relevant `docs/adr/ADR-*.md` before designing or naming things. See `docs/agents/domain.md`.
- **Issue tracker**: Issues live in **Linear**, team **TrieOH** (key `TRI`), synced to GitHub. Use the Linear MCP tools. See `docs/agents/issue-tracker.md`.
- **Triage labels**: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix` — see `docs/agents/triage-labels.md`.
