# Univents

## Clearer check-ins and team invites

- **Date:** 2026-12-23
- **Tag:** univents/v0.31.0
- **Type:** improved
- **For:** users, developers

Running your event with a team is now a little easier.

- **Check-in times you can trust**: each attendee keeps the time they first arrived, even if their badge is scanned again.
- **Clearer help when adding your team**: if someone doesn't have a Univents account yet, we now tell you, so you can ask them to sign up first.

For developers: the attendance list now includes `updated_at`, and adding a member without an account answers `member-account-not-found`.

## Email change confirmation, account gate, and infrastructure updates

- **Date:** 2026-12-22
- **Tag:** univents-ui/v0.19.1
- **Type:** new
- **For:** users, developers

This release brings new account security flows, upgraded image moderation, and direct API routing to the Univents website:

- **Email change confirmation & password setup**: added dedicated screens to confirm email address changes and set or reset account passwords with clearer status feedback.
- **Account gate**: protected actions now prompt users through an account gate when account setup or verification is required before continuing.
- **Image moderation**: upgraded uploaded image moderation to use Mistral for more reliable content checks.
- **Direct API routing**: the website now communicates directly with the Univents API through Cloudflare service bindings, reducing request overhead and forwarding real client IPs natively.

![The new email change confirmation page in Univents](../../assets/patch-notes/univents/2026-12-22-confirm-email-change.webp)

![The new password setup page in Univents](../../assets/patch-notes/univents/2026-12-22-set-password.webp)
