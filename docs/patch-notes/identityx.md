# IdentityX

## We hear about broken pages now

- **Date:** 2026-12-29
- **Tag:** identityx-ui/v0.18.0
- **Type:** new
- **For:** users

When a page breaks in your browser, IdentityX now reports the error to us, so we can fix it without waiting for someone to tell us. The report has the error, the page, your browser and the version of the site. It doesn't say who you are.

After you log in, we also count the pages you visit and where you click, but never the text you click on. You can turn all of this off in your account settings, under usage analytics.

## Profile photo fixes and organization audit logs

- **Date:** 2026-12-26
- **Tag:** identityx-ui/v0.17.0-hotfix.1
- **Type:** fixed
- **For:** users, developers

We fixed an issue that could prevent you from saving your profile after uploading a photo. When you upload a profile photo, an organization logo or a project logo, IdentityX now preserves the full image. It scales the longest side down to 256 pixels if needed.

Organization owners and admins can now open **Settings → Audit log** to review events across the organization and all its projects. Filter by event to find changes such as a member's role update or the creation of an API key.

If an audit log fails to load, you'll see an error and a button to try again.

![Organization audit log showing membership changes, API key creation and a failed update](../../assets/patch-notes/identityx/2026-12-26-organization-audit-log.png)

## Legal documents, project safety and a simpler workspace

- **Date:** 2026-12-26
- **Tag:** identityx-ui/v0.17.0
- **Type:** new
- **For:** users, developers

### A simpler workspace

Your projects and organizations are now two tabs of the same page, and every organization's page works the same way. The bar at the top stays the same as you move around, with your notifications, your account and a quick way to switch projects.

![The workspace, with the Projects and Organizations tabs](../../assets/patch-notes/identityx/2026-12-25-workspace.webp)

### Legal documents

Write your project's terms of service and privacy policy, and keep every version.

- **Revision**: fixes the wording. It applies right away and notifies nobody.
- **Major update**: active users are told by email and accept again. It takes effect in 30 days or more.

You can save a draft, schedule it for a day, and see who accepted each version.

![The versions of a project's terms of service](../../assets/patch-notes/identityx/2026-12-25-legal-documents.webp)

### Project settings

- **Verification**: a checklist shows what your project still needs. A project that isn't verified takes up to 50 users.
- **Bans**: keep someone out of your project. They get the reason by email, and you can undo it.
- **Audit log**: see the security and administrative events of your project.

![The verification checklist in a project's settings](../../assets/patch-notes/identityx/2026-12-25-verification.webp)

### Introspect

Paste an IdentityX token or API key to see what it says and check that it's genuine. Tokens are read in your browser and never sent anywhere. You don't need an account to use it.

![A token opened in Introspect, with a valid signature](../../assets/patch-notes/identityx/2026-12-25-introspect.webp)

### Also in this release

- **Find people by name**: when you ban someone or transfer a project, search for the person instead of pasting an ID.
- **Cleaner editors**: the email and JSON editors have more room and fewer buttons.
- **Projects directory**: a public page lists the projects on IdentityX, and anyone can report one.
- **Usage analytics**: you can turn it off in your account's privacy settings.

## Legal documents, bans and verified projects

- **Date:** 2026-12-26
- **Tag:** identityx/v0.63.0
- **Type:** new
- **For:** users, developers

Projects can now run their own terms, moderation and records through the API.

- **Terms and privacy policy**: publish versions of both, ask people to accept again when something big changes, and see who accepted. Tokens carry `legal_acceptance_due` when someone still has to accept.
- **Bans**: keep someone out of your project. They're signed out right away, get the reason by email, and you can undo it.
- **Audit log**: see who did what in your project or organization, and your own activity.
- **Verified projects**: a project becomes verified when it meets every item on its checklist, like a verified domain and a confirmed support email. The others stop taking new accounts at 50 people. Projects that already exist have 60 days before that applies.
- **Public directory**: every active project is now listed with its name, description, logo and verified domain, and anyone can report one.
- **Deleted for good**: deleted projects and organizations are erased after 30 days, with their users.

Sign-in is safer too:

- An account now goes only to whoever proves its email. If Google or GitHub hasn't verified an address, the sign-in answers `oauth-email-unverified`.
- An invitation stops working when whoever sent it could no longer send it.

## New rules for API keys and terms of service

- **Date:** 2026-12-26
- **Tag:** identityx/v0.63.0
- **Type:** breaking
- **For:** developers

- **API keys belong to a project's actor**: `subject_id` is now required to create one. Admins and owners make keys for services and machines, and those make keys for the project's users.
- **Keys of IdentityX accounts stopped working**: use a key of a service in your project instead.
- **Keys can't do what needs a role in the project**, like changing email templates or login providers. Sign in to do that.
- **Terms of service moved**: `/projects/{project_id}/terms-of-service` is gone. Use `/projects/{project_id}/legal-documents/terms`, with the text in Markdown.
- **New reasons to refuse a sign-in**: `account-banned`, `project-banned` and, for new accounts, `sign-ups-closed`. Show people the reason in the answer.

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
