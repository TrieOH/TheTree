# Univents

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
