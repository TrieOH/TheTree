# Payssage

## Direct API connection via service bindings

- **Date:** 2026-12-22
- **Tag:** payssage-ui/v0.6.1
- **Type:** improved
- **For:** developers

The Payssage website now communicates directly with the Payssage API through Cloudflare service bindings instead of routing over the public network, reducing request overhead and forwarding real client IPs natively for logging and rate limiting.
