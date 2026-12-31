# Repo tour

- **Order:** 4
- **Summary:** The folders in TheTree, and what is inside an API.

## Top level

| Folder | What's in it |
| --- | --- |
| `api/` | The five Go APIs: `identityx`, `payssage`, `informd`, `univents`, `wspr`. `api/problems.yml` holds the errors they all share. |
| `front/` | The web apps, one folder each |
| `lib/go/` | Go code the APIs share: the HTTP server, database, jobs, telemetry |
| `lib/ts/` | TypeScript packages the apps share: API clients, UI components |
| `sdk/` | Public SDKs for IdentityX and Payssage, in Go and TypeScript |
| `docs/` | Decisions (`adr/`) and these guides (`onboarding/`) |
| `e2e/` | End-to-end tests |
| `tools/` | Scripts the build and the git hooks use |

The `justfile` holds the API commands. Run `just` to list them.

`tools.versions` pins the version of every tool except Bun, which `package.json` pins.

## Inside an API

Every API has the same layout. Using `api/identityx`:

| Path | What it is |
| --- | --- |
| `api-spec.yml` | The shared part of the OpenAPI spec. `just gen` adds each feature's `spec.yml` paths to it. |
| `problems.yml` | The errors only this API returns |
| `cmd/identityx/` | `main`, the entry point |
| `internal/app/` | Startup: the env vars this API reads (`config.go`), wiring, auth middleware, and the error mapper |
| `internal/features/<name>/` | One folder per feature, such as `projects` or `api_keys` |
| `internal/rules/<name>/` | Whether something may happen, such as `authz`. A rule never changes anything. |
| `internal/jobs/` | Jobs that involve several features, such as erasing deleted data |
| `internal/testsetup/` | For tests only: a database, and people and projects to put in it. In some APIs, `testsetup/api` starts the whole API over it. |
| `tests/features/<name>/`, `tests/oracles/` | The tests that need a database, one folder per feature, and the oracles. Unit tests sit next to the code. |
| `db/migrations/`, `db/queries/` | SQL. sqlc turns the queries into Go. |
| `models/` | Go types the features share |
| `gen/` | Everything `just gen` writes: the bundled spec, the server and its handlers, the DB, the problems and the named errors. Never committed, never edited. |
| `cloudflare/` | The Worker that runs this API in production |
| `Dockerfile` | The image built from source, for compose and local runs. Releases ship `api/Dockerfile.release` instead, with the binary the deploy's checks tested. |

A feature folder, using `internal/features/projects`:

| File | What it is |
| --- | --- |
| `spec.yml` | The routes this feature serves, and the types and errors only it uses |
| `operations.go` | The logic: `Deps`, `Operations`, `New` and every operation. It calls the queries on the generated `db.DB`. |
| `jobs.go` | The work this feature does after a response or on a schedule, when it has any |

To find the code for a route, find the route in a feature's `spec.yml`. The operation is right next to it.

## Inside `front/`

| Folder | What it is | Built with |
| --- | --- | --- |
| `payssage` | The Payssage app | React, TanStack Start |
| `identityx-solid` | The IdentityX app | Solid |
| `informd-solid` | The Informd app | Solid |
| `univents-solid` | The Univents app | Solid |
| `portal` | This portal | Solid |
| `trieoh` | The TrieOH company site | Solid |
| `trieoh-style-guide` | The design system, at `styles.trieoh.com` | Solid |
| `trieoh-components` | A catalog of the shared UI components | Solid |

`bun identityx dev`, `bun univents dev` and `bun informd dev` run the Solid apps in `front/identityx-solid`, `front/univents-solid` and `front/informd-solid`.

## Shared TypeScript packages

A package's name says which framework it may use:

- a `-react` suffix: React only
- a `-solid` suffix: Solid only
- no suffix: neither

`bun check:boundaries` fails when a package breaks this rule.

The ones you'll meet first:

- `lib/ts/<api>/`: the generated client for that API
- `lib/ts/api-client/`: the fetch code every client goes through
- `lib/ts/ui-react/`, `lib/ts/ui-solid/`: UI components

## Generated code

Git ignores code that is built from the specs and the SQL:

- `gen/` in each API
- the clients under `lib/ts/<api>/client/`
- every `worker-configuration.d.ts`

`just gen` rebuilds all of it. If an import is missing after a pull, run `just gen`.
