# Payssage

## A new Payssage website

- **Date:** 2026-12-31
- **Tag:** payssage-ui/v0.7.0
- **Type:** new
- **For:** users

We rebuilt the Payssage website from the ground up. You now pick a wallet at the top to see everything about it.

![The new overview of a wallet, with its approved volume and an open dispute](../../assets/patch-notes/payssage/2026-12-31-overview.webp)

![Customizing the overview, with blocks to move, add or remove](../../assets/patch-notes/payssage/2026-12-31-dashboard.webp)

**Your money**

- **Overview**: see what needs your attention, such as open disputes and webhooks that are failing.
- **Your own overview**: choose which blocks to show, move them around, or start from a ready-made layout.
- **Transactions**: filter by period, follow charts, open a payment to see its timeline, and export the list to a spreadsheet.
- **Refunds and disputes**: refund all of a payment, an amount or single items, and cancel a payment that is still waiting.
- **Sellers and groups**: pause a seller, and see the totals of each group of payments.

![The transactions page, with filters, totals and charts](../../assets/patch-notes/payssage/2026-12-31-transactions.webp)

![A refunded payment, with its items and timeline](../../assets/patch-notes/payssage/2026-12-31-payment.webp)

**Your wallet and team**

- **Webhooks**: test, pause and change the secret of each endpoint, check every delivery and send it again.
- **Settings**: set your fee, allow donations, and move between sandbox and production.
- **Transfer and delete**: hand over a wallet or an organization, and restore what you deleted.
- **Audit log and notifications**: see who changed what, and get told about disputes, invitations and failing webhooks.
- **Team roles**: when you add someone to your organization, you now only see the roles you can give, member and admin.

![The webhooks page, with an endpoint and its deliveries](../../assets/patch-notes/payssage/2026-12-31-webhooks.webp)

**Your account**

- **Forgot your password?** You can now ask for a link by email and choose a new one.
- **Account page**: change your photo, download your data or close your account.
- **Terms and privacy**: both have their own page, and you accept them when you create your account. When they change, a notice shows the deadline to accept the new version.

![The new account page in Payssage](../../assets/patch-notes/payssage/2026-12-31-account.webp)

## More accurate card messages

- **Date:** 2026-12-23
- **Tag:** payssage/v0.26.1
- **Type:** fixed
- **For:** users, developers

When a card can't be processed and the bank gives no reason, Payssage no longer says the card has expired.

For developers: these payments now have `other` as their `status_detail`, instead of `expired_card`.

## Smoother payments and safer teams

- **Date:** 2026-12-23
- **Tag:** payssage/v0.26.0
- **Type:** improved
- **For:** users, developers

Taking payments with Payssage is now more reliable, and you have more control over what your team can see.

- **More reliable checkout**: we fixed a problem that stopped new payments from being created.
- **One order, one payment**: if a checkout is sent again with the same order ID, Payssage finds the payment already in progress instead of starting another one.
- **Clearer refunds**: a refunded payment now always shows as refunded.
- **Private webhook settings**: only the wallet's owner and the organization's admins can see or change them.
- **Simpler team roles**: new people join your organization as a member or an admin, and it always keeps a single owner.

For developers: send your order's ID as `external_id` to use the one-payment protection.

## Direct API connection via service bindings

- **Date:** 2026-12-22
- **Tag:** payssage-ui/v0.6.1
- **Type:** improved
- **For:** developers

The Payssage website now communicates directly with the Payssage API through Cloudflare service bindings instead of routing over the public network, reducing request overhead and forwarding real client IPs natively for logging and rate limiting.
