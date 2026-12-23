---
name: univents
description: Use the Univents API (events, editions, tickets, products, programs, checkout, refunds, badges, certificates). Use when working on or calling api/univents, creating a test event, or testing a purchase end to end.
---

# Univents

- **Run it:** `just run univents`, on `http://localhost:8081`. It starts IdentityX and Payssage too.
- **First setup:** steps 2 to 5 of `docs/onboarding/local-setup.mdx`.
- **Routes:** `api/univents/internal/features/*/spec.yml`. Words: `CONTEXT.md`.

Sign in as a user of the Univents project in IdentityX, and send the token as `Authorization: Bearer`.

## Create an event people can buy from

1. `POST /events`, then `POST /events/{event_id}/publish`.
2. Connect payments with `POST /events/{event_id}/payments/connect`, which needs a real provider login, then `/payments/complete`. The seller must be on the wallet in `PAYSSAGE_WALLET_ID`.
3. `POST /events/{event_id}/editions`, then `POST /editions/{edition_id}/publish`.
4. Add what's for sale: `POST /editions/{edition_id}/ticket-types`, `/products` or `/programs`. A program's dates are its occurrences: `POST /programs/{program_id}/occurrences`.

## How a purchase works

1. `POST /editions/{edition_id}/checkout` reserves the items and creates the Payssage intent. The purchase is `pending`.
2. Payssage's webhook, `POST /webhooks/payssage`, makes it `approved`. Nothing else confirms a payment, not even a card that was charged at once.
3. `POST /purchases/{purchase_id}/refund` asks for a full refund. The purchase stays `approved` until the refund webhook arrives.

A free order skips the payment and is `approved` at once.

## Easy to get wrong

- Univents won't start if it can't read its wallet. `PAYSSAGE_API_KEY` is Payssage's own service key, not Univents'.
- An unpaid purchase expires after about 10 minutes and frees its items.
- Someone who may not know a purchase exists gets 404, not 403.
- `GET /ws` and `GET /editions/{edition_id}/store/stream` are raw routes, described at the top of `api/univents/api-spec.yml`. A `/ws` token works once and lasts 10 minutes, so ask for a new one to reconnect.
- For the shape of a badge's or certificate's `design_data`, copy `default-template.ts` in `front/univents-solid/src/features/badges` or `certifications`. The examples in the specs are too small to use.
