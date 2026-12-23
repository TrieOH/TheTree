# IdentityX

## Faster project creation and steadier logins

- **Date:** 2026-12-22
- **Tag:** identityx/v0.62.3
- **Type:** improved
- **For:** users, developers

Creating a project no longer takes several seconds.

When many people sign in at the same moment, logins now wait their turn. If the wait passes 10 seconds, the API answers 503 with `password-queue-full`: retry a few seconds later.

## New IdentityX website and dashboard

- **Date:** 2026-12-22
- **Tag:** identityx-ui/v0.16.0
- **Type:** new
- **For:** users, developers

IdentityX now runs on a completely rebuilt website and dashboard, designed for faster navigation, clearer workflows, and a unified experience across personal accounts, organizations, and projects.

### Website & authentication

The landing page and authentication flows have been redesigned from the ground up with cleaner layouts, clearer validation and error states, and smoother transitions across sign-in, sign-up, password recovery, and password reset.

![The new IdentityX landing page](../../assets/patch-notes/identityx/2026-12-22-landing.webp)

![The new IdentityX sign-in page](../../assets/patch-notes/identityx/2026-12-22-auth.webp)

![The new IdentityX forgot password page](../../assets/patch-notes/identityx/2026-12-22-forgot-password.webp)

![The new IdentityX reset password page](../../assets/patch-notes/identityx/2026-12-22-reset-password.webp)

### Account, organizations & projects

Managing workspaces is now centralized in a faster directory with prefetching and clear separation between personal projects and organizations:

- **Account settings**: manage your profile, moderated avatar uploads, preferences, inbox, and pending invitations from a single place.
- **Organizations**: create and switch between organizations, manage members and invitations, and organize team projects under a shared workspace.

![The new IdentityX projects dashboard](../../assets/patch-notes/identityx/2026-12-22-console.webp)

![Organization dashboard in IdentityX](../../assets/patch-notes/identityx/2026-12-22-organization.webp)

![The new IdentityX account settings page](../../assets/patch-notes/identityx/2026-12-22-account.webp)

### Project dashboard

Every project now has a dedicated dashboard with full self-service configuration:

- **Directory & access**: browse project actors, manage team members and pending invitations in separate tabs, and configure OAuth providers and API keys (including key revocation).
- **Profiles & compliance**: build custom user profile schemas visually or directly in JSON, and author or update your project's Terms of Service with the built-in editor.
- **Branding & delivery**: customize transactional email templates (with one-click reset to defaults) and verify custom domains with inline DNS record instructions.
- **Direct API routing**: the website now talks directly to the IdentityX API over Cloudflare service bindings, reducing network hops and forwarding real client IPs natively.

![Project overview in the IdentityX dashboard](../../assets/patch-notes/identityx/2026-12-22-project-overview.webp)

![Project actors directory in the IdentityX dashboard](../../assets/patch-notes/identityx/2026-12-22-project-actors.webp)

![Project members and invitations in the IdentityX dashboard](../../assets/patch-notes/identityx/2026-12-22-project-members.webp)

![Visual profile schema builder in the IdentityX dashboard](../../assets/patch-notes/identityx/2026-12-22-project-profiles.webp)

![Email template editor in the IdentityX dashboard](../../assets/patch-notes/identityx/2026-12-22-project-emails.webp)

![Terms of Service editor in the IdentityX dashboard](../../assets/patch-notes/identityx/2026-12-22-project-tos.webp)

![Domain verification in the IdentityX dashboard](../../assets/patch-notes/identityx/2026-12-22-project-domain.webp)

![OAuth provider management in the IdentityX dashboard](../../assets/patch-notes/identityx/2026-12-22-project-oauth.webp)

![API keys management in the IdentityX dashboard](../../assets/patch-notes/identityx/2026-12-22-project-api-keys.webp)

![Project settings in the IdentityX dashboard](../../assets/patch-notes/identityx/2026-12-22-project-settings.webp)
