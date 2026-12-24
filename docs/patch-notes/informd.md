# Informd

## Direct API connection via service bindings

- **Date:** 2026-12-22
- **Tag:** informd-ui/v0.5.1
- **Type:** improved
- **For:** developers

The Informd website now communicates directly with the Informd API through Cloudflare service bindings instead of routing over the public network, reducing request overhead and forwarding real client IPs natively for logging and rate limiting.
