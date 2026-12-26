# Informd

## Your account, terms and privacy

- **Date:** 2026-12-25
- **Tag:** informd-ui/v0.7.0
- **Type:** new
- **For:** users

- **Account page**: download your data, turn off usage analytics or close your account. After closing it, you have 30 days to change your mind.
- **Terms and privacy**: both have their own page, and you accept them when you create your account. When they change, a notice shows the deadline to accept the new version.
- **Email links**: confirming your email and choosing a new password now have their own pages.

People who answer your forms don't need to do anything.

![The new account page in Informd](../../assets/patch-notes/informd/2026-12-25-account.webp)

## New Informd website

- **Date:** 2026-12-24
- **Tag:** informd-ui/v0.6.0
- **Type:** new
- **For:** users

Informd's website has been rebuilt. It looks and works the same, and it fixes two problems:

- Sending a form's answers now works. The old website sent them in a format Informd refused.
- You can now create fields with a list of options, which failed for the same reason.

You'll need to sign in again once.

## Direct API connection via service bindings

- **Date:** 2026-12-22
- **Tag:** informd-ui/v0.5.1
- **Type:** improved
- **For:** developers

The Informd website now communicates directly with the Informd API through Cloudflare service bindings instead of routing over the public network, reducing request overhead and forwarding real client IPs natively for logging and rate limiting.
