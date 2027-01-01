## Releases & Tags

Pushing a tag deploys to production. Create or push tags only when the user asks, one tag per `git push` (several at once don't trigger the deploy). Tags look like `<backend>/v1.2.3`, `<app>-ui/v1.2.3` or `pages/<dir>/v1.2.3`.

## Backends

Generated files (`gen/` in each API, orval TS clients, `worker-configuration.d.ts`) are gitignored. Run `just gen` after changing a spec, `problems.yml`, SQL queries, or a type in `models/`.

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

Unit tests sit next to the code. A test that needs a database goes in the backend's `tests/features/<feature>`, and an oracle in `tests/oracles` (ADR-0067). New integration tests start the whole app and send it requests, on a real Postgres. In IdentityX, write them in a suite that embeds `identityxtest.Suite`, and copy the style of `TestProfiles` in `api/identityx/tests/features/profiles`: call operations by name on the generated client, one step per line, with the body in a variable, then `NoProblem` or `IsProblem`. Start each test with `s.Seed`, and send only the requests the test is about. The suite goes in `suite_test.go`, and each other file is named after what it tests. Don't put "http" in a file's name, fields in a suite, or a helper framework in a folder. The other backends still use `testsetup/api` (ADR-0068): copy `api/payssage/tests/features/intents/donations_test.go`. Fake only what's outside the backend: one fake server per service in `testsetup/api`, shared by every test, or Mockio in unit tests. Never write a fake for a single test.

## Commits & Hooks

Don't bypass the git hooks with `--no-verify` unless the user allows it. In a new worktree, run `bun install` first, or the hooks silently don't run.

## Domain Docs

Before designing or naming things, read `CONTEXT.md` and the related ADRs in `docs/adr/`, use their words, and tell the user if your idea goes against an ADR.

## Issues

Issues for this repo live on Linear and GitHub.
