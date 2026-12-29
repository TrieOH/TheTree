---
name: informd
description: Use the Informd API (forms, drafts, versions, responses, organizations, namespaces, groups). Use when working on or calling api/informd, creating a form, or sending answers to one.
---

# Informd

- **Run it:** `just run informd`, on `http://localhost:8083`. It starts IdentityX too. To take its settings from WSPR, use `wspr run -- just run informd`.
- **First setup:** steps 2 to 4 of `docs/onboarding/local-setup.mdx`.
- **Routes:** `api/informd/internal/features/*/spec.yml`. Words: `CONTEXT.md`.

Sign in as a user of the Informd project in IdentityX, and send the token as `Authorization: Bearer`.

## From a new form to an answer

1. `POST /forms` creates an empty form.
2. `GET /forms/{form_id}/draft`, then `PUT` it back with the pages, their questions and the same `revision`.
3. `POST /forms/{form_id}/publish` makes version 1 and opens the form.
4. `GET /forms/{form_id}/answerable` shows it, and `POST /forms/{form_id}/responses` sends the answers. Both are public.
5. For the form's people: `GET /forms/{form_id}/responses` lists them, `/results` puts them together and `/responses.csv` downloads them. All three take the same filters.

An app uses an app key instead, as `X-API-KEY`: `POST /organizations/{organization_id}/keys`, or the same for a namespace or a group. It reaches only what is inside of it. Operations that take one say so under `security`.

To let an app's own people answer, its server creates a session with `POST /forms/{form_id}/sessions`, and their browser sends its `token` as `X-Form-Session`. A Go server does all this with `sdk/go/Informd`.

## Easy to get wrong

- `PUT /draft` takes the whole form: what you leave out is removed. Keep the `id` of what was there, or its answers are no longer put together.
- A 409 `draft-changed` means someone saved meanwhile. Get the draft again.
- An answer is the value itself, by the question's ID: `"Ana"`, `7`, an option's ID or a list of them.
- A new setting also goes in Informd's list in `compose.yml`, or its container never sees it.
