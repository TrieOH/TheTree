## Releases & Tags

Pushing a tag deploys to production. Create or push tags only when the user asks, one tag per `git push` (several at once don't trigger the deploy). Tags look like `<backend>/v1.2.3`, `<app>-ui/v1.2.3` or `pages/<dir>/v1.2.3`.

## Backends

Generated files (sqlc, bundled `api-spec.gen.yml`, `internal/openapi`, `internal/problems`, orval TS clients, `worker-configuration.d.ts`) are gitignored. Run `just gen` after changing a spec, `problems.yml`, SQL queries, or a type in `models/`.

API types are Go structs in `models/`; the spec only names them (`x-go-type: models.X`). Rules go in `validate` tags, `// @ text` is what clients read. Changing a struct changes the API: check with `just ts contract`. See `docs/backend/spec-and-codegen.mdx`.

Declare errors in the spec, not by hand in Go. See `docs/backend/errors.mdx`.

Commit everything `go mod tidy` changes, even in modules you didn't touch.

## Front-End Apps

- **SolidJS 2.x apps**: Read `front/portal/AGENTS.md` or `front/univents-solid/AGENTS.md` before editing Solid code — Solid is not React and ships versioned diagnostic skills in `node_modules`.
- **Package boundaries**: TS package names encode their framework (`-react`, `-solid`, or no suffix for framework-agnostic). `bun check:boundaries` fails on cross-framework imports.

## Everyday Commands

Run `just` to list all commands; run front-end scripts with `bun` from the repo root.

Write commands that stop at the first error and show progress as they run. Run anything that can take more than about 30 seconds in the background, and never wait for it with a blocking command (`sleep`, `until`, a long `timeout`): the user can't talk to you meanwhile. End your turn instead. When it finishes, say how it ended, even when it failed.

## Testing

Go tests run on a real Postgres, seeded with the backend's `internal/testseed`. Copy the style of `api/identityx/internal/features/authn/register_tos_test.go`. Mock only what's outside the backend, with Mockio; don't hand-write fakes.

## Commits & Hooks

Don't bypass the git hooks with `--no-verify` unless the user allows it. In a new worktree, run `bun install` first, or the hooks silently don't run.

## Domain Docs

Before designing or naming things, read `CONTEXT.md` and the related ADRs in `docs/adr/`, use their words, and tell the user if your idea goes against an ADR.

## Issues

Issues for this repo live on Linear and GitHub.
