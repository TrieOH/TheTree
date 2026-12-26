# Univents

## Clear terms and control over your data

- **Date:** 2026-12-26
- **Tag:** univents-ui/v0.20.0
- **Type:** new
- **For:** users

- **Terms and privacy**: you now read and accept them when you create your account. When they change, a notice shows the deadline to accept the new version.
- **Your data**: download a copy of what we keep about you, in your profile settings.
- **Usage analytics**: you can turn it off in the same place.
- **Close your account**: you have 30 days to change your mind. Just sign in again.
- **Banned accounts**: you now see the reason and who to contact.

![Creating an account in Univents, with the terms and the privacy policy to accept](../../assets/patch-notes/univents/2026-12-25-sign-up.webp)

![The account options in the Univents profile settings](../../assets/patch-notes/univents/2026-12-25-account.webp)

## Safer edits and clearer check-ins

- **Date:** 2026-12-23
- **Tag:** univents/v0.32.0
- **Type:** improved
- **For:** users, developers

- **Clearer check-ins**: if someone's ticket is still waiting for payment, your team now sees that right away.

For developers: when you update an event, edition, ticket type, product variant or program, optional fields you leave out now keep their value. Send `null` to clear them. Two fields are still cleared when left out: a program's `description` and an occurrence's `max_capacity`.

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
