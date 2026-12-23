---
name: informd
description: Use the Informd API (forms, steps, fields, responses, namespaces). Use when working on or calling api/informd, creating a form, or sending answers to one.
---

# Informd

- **Run it:** `just run informd`, on `http://localhost:8083`. It starts IdentityX too. To take its settings from WSPR, use `wspr run -- just run informd`.
- **First setup:** steps 2 to 4 of `docs/onboarding/local-setup.mdx`.
- **Routes:** `api/informd/internal/features/*/spec.yml`. Words: `CONTEXT.md`.

Sign in as a user of the Informd project in IdentityX, and send the token as `Authorization: Bearer`.

## From a new form to an answer

1. `POST /forms` creates a draft.
2. `POST /forms/{form_id}/steps`, then `POST /forms/{form_id}/steps/{step_id}/fields`. A `select` field also needs `select_config`.
3. `POST /forms/{form_id}/open` lets people answer.
4. `GET /forms/{form_id}/asnwerable` shows the form, and `POST /forms/{form_id}/responses` sends the answers. Both are public.

## Easy to get wrong

- `asnwerable` is misspelled on purpose. Apps depend on it, so don't fix it.
- `PUT` on steps or fields replaces the whole list. Send every item, with the `id` of the ones that already exist.
- To edit a closed or archived form, use `POST /forms/{form_id}/redraft` first.
- A new setting also goes in Informd's list in `compose.yml`, or its container never sees it.
