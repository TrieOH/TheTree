---
name: payssage
description: Use the Payssage API (wallets, sellers, payment intents, refunds, webhooks, test mode). Use when working on or calling api/payssage, testing a payment, or receiving its webhooks.
---

# Payssage

- **Run it:** `just run payssage`, on `http://localhost:8082`. It starts IdentityX too.
- **Set up the wallet Univents uses:** step 5 of `docs/onboarding/local-setup.mdx`.
- **Routes:** `api/payssage/internal/features/*/spec.yml`. Words: `CONTEXT.md`.

## Test a payment without MercadoPago

These need `TEST_MODE=true` in `api/payssage/.env`, or they answer 503. Never turn it on in production.

- `POST /testmode/intents/create` makes an intent with the status you choose. It needs a wallet and a seller.
- `POST /testmode/intents/{intent_id}/refund` turns a `succeeded` intent into `refunded`.

A real payment is `POST /wallets/{wallet_id}/intents`. Send your order's ID as `external_id`, so a retry returns the same intent instead of charging twice.

## Webhooks to our tenants

Payssage posts `event_id`, `intent_id`, `order_id`, `group_id`, `sandbox`, `wallet_id`, `provider`, `external_id`, `event_type`, `status_detail` and `payload`. Your order's ID is `order_id`; `external_id` is the provider's payment ID.

`X-Payssage-Signature` is the hex HMAC-SHA256 of the raw body, made with the endpoint's secret. Check it against the exact bytes received. Any answer outside 2xx is retried.

## Easy to get wrong

- A person creates a wallet and owns it. An app uses a key of that wallet (`POST /wallets/{wallet_id}/keys`), never an IdentityX key.
- For a local webhook, use the Docker name (`http://univents:8080/...`), not `localhost`, and add that host to `WEBHOOK_TRUSTED_HOSTS`. Internal hosts are blocked otherwise.
- A seller only comes from the provider's login (`POST /providers/{provider}/connect`). No route creates one.
- Never log a provider's request or response body. They carry the payer's email, CPF and our credentials.
