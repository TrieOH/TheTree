# Informd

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
