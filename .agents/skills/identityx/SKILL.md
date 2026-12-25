---
name: identityx
description: Use the IdentityX API (accounts, projects, organizations, API keys, login). Use when working on or calling api/identityx, or when another backend needs its IdentityX project and key.
---

# IdentityX

- **Run it:** `just run identityx`, on `http://localhost:8080`. Emails land in Mailpit, on `localhost:8025`.
- **First setup, and keys for the other backends:** steps 2 to 4 of `docs/onboarding/local-setup.mdx`.
- **Routes:** `api/identityx/internal/features/*/spec.yml`. Words: `CONTEXT.md`.

## The first setup, with curl

```sh
API=http://localhost:8080
# 1. First account, a super admin. Works once, then answers 409. Returns access_token.
curl -s -X POST $API/auth/setup -H 'Content-Type: application/json' -d '{"email":"<email>","password":"<password>"}'
AUTH="Authorization: Bearer <access_token>"
# 2. A project per backend. brand_slug starts its API keys. Returns id.
curl -s -X POST $API/projects -H "$AUTH" -H 'Content-Type: application/json' -d '{"name":"Payssage","brand_slug":"payssage"}'
# 3. A service actor in it. Returns id.
curl -s -X POST $API/projects/<project_id>/actors -H "$AUTH" -H 'Content-Type: application/json' -d '{"type":"service","auth_method":"api_key","email":"<email>"}'
# 4. Its key. raw_key is shown only once.
curl -s -X POST $API/projects/<project_id>/api_keys -H "$AUTH" -H 'Content-Type: application/json' -d '{"subject_id":"<actor_id>","name":"local","env":"sandbox"}'
```

Put the project ID and the key in the backend's `.env`, as `IDENTITY_X_PROJECT_ID` and `IDENTITY_X_API_KEY`, then start it again with `just run`.

## Easy to get wrong

- Until `/auth/setup` runs, other calls answer 503 `setup-required`.
- To act as an app's user, pass `?project_id=` to both `/auth/register` and `/auth/login`. Without it, you get a platform account.
- Routes with `x-scope: platform-only` refuse project users.
- A service actor is a project user, not a member. It has no role in the project.
- People join an organization or a project by accepting an invitation. There is no route that adds a member directly.
- Dropping the database makes every other backend's project ID and key useless. Create them again.
