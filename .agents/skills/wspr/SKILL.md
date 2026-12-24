---
name: wspr
description: Use WSPR, our secret manager (its API and the wspr command). Use when working on api/wspr or cli/go/wspr, or when starting a service with its secrets from WSPR.
---

# WSPR

- **Run it:** `just run wspr`, on `http://localhost:8084`. It doesn't need IdentityX.
- **First setup, and running Informd from it:** `api/wspr/README.md`.
- **Routes:** `api/wspr/internal/features/*/spec.yml`. Why it's built this way: ADR-0028.
- **The command:** `wspr --help`, or `wspr <command> --help`.

There are two programs: `api/wspr/cmd/wspr-server` is the API, and `cli/go/wspr` is the command people and services use.

## Easy to get wrong

- `wspr` may be logged in to production. Run `wspr status` before any command that changes something.
- Never print a secret, put one in a commit or write one to a log. Start programs with `wspr run -- <command>` instead of copying values out.
- Losing `WSPR_ROOT_KEY` loses every secret.
- A changed secret reaches a service the next time it starts.
- `cli/go/wspr` must never import `pgx` or the kit. A `cli/go/wspr/vX.Y.Z` tag publishes the command, and that version can never be changed.
