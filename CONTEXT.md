# TrieOH

The words we use for TheTree's products and code, and what each one means. When two words could name the same thing, the one here wins. Why things are built this way lives in `docs/adr/`.

## IdentityX

**Actor**:
Anything that can sign in: a person, a service or a machine.
_Avoid_: user, account (except for a project user, below)

**Organization**:
The top-level tenant. Its members are a member, an admin or an owner.

**Organization visibility**:
Whether an organization is `private` (default) or `public`. Private organizations are invisible to non-members (any org-scoped route answers 404); public organizations expose their profile by handle.

**Organization profile**:
An organization's entry in the unified `profiles` table, owning its unique handle (formerly slug) and visibility alongside actor profiles.

**Invitation**:
An offer for an actor to join an organization with a given role. Membership is granted only when the invited actor accepts, not by direct add.

**Invitation**:
An offer to join an organization, for whoever has an email address. Nobody is in until they accept.
_Avoid_: adding a member

**Transfer**:
An organization handed over to one of its members, or a wallet to an organization or a person. Nothing moves until they accept.

**Finance**:
An organization role that also refunds and reads reports, but changes nothing else.

**Audit log**:
Who did what, to what, when, from where, and if it worked. It only grows.
_Avoid_: history, which is about payments

**Notification**:
An in-app message delivered to an actor for events like an organization invitation or a new version of a legal document.

**Project**:
A workspace inside an organization. API keys and profiles belong to a project.

**Project user**:
An actor that belongs to a project, like someone who signed up to an app built on it. It has no role in the project.

**Project member**:
An actor with a role in the project: member, admin or owner. Someone with a role in the project's organization counts as a project member with the same role.

**Platform role**:
A role on IdentityX itself: support, admin or super admin. It's not a role in any organization or project.

**Ban**:
What keeps a person out of one scope, or closes a project, until an admin lifts it. It deletes nothing, and signing in never lifts it. Deactivation is something else: the person's own choice to leave.

**Blocked project**:
A project nobody can enter because it was banned, or because it's a personal project whose owner was.

**Warning**:
What IdentityX's admins tell a project's owner to change, sometimes with a deadline.

**Report**:
What somebody outside tells IdentityX about a project. Only IdentityX's admins see it, and it never bans anything by itself.

**Access check**:
The one place an API asks "may this caller do this?". An unknown resource answers 404 and a missing role answers 403 — except for organizations, where non-members receive 404 so a private organization is indistinguishable from a non-existent one.

**Scope**:
A limit on which kind of caller may use a route, set with `x-scope` in the spec. Today there's one: `platform-only`, for callers that aren't in a project.

**OAuth provider**:
A login a project turns on, like Google or GitHub.

**Account**:
The one human actor a scope (the platform, or one project) holds per email. It can have a password and linked identities at once; its auth method only records how it was first created.

**Linked identity**:
An OAuth provider account attached to an account, at most one per provider. Signing in with a new provider account whose email already has an account links it there; a signed-in account can also link and unlink providers itself.

**Password setup**:
The state of an account with no password, like one that only ever signed in with a provider. Until it sets one, every other authenticated route answers 403 password-setup-required.

**Profile**:
A person's public face in IdentityX: name, picture and socials.

**Profile schema**:
The versioned shape a project's profiles follow. When a new version arrives, profiles that fit it move to it, and the rest are flagged for an admin.

**Audit log**:
The append-only record of who did what in IdentityX. Entries outlive what they name. Each action is important (kept 5 years) or routine (kept 6 months). A **user** in it is any actor's account, as a target.

**Legal document**:
The terms of service or the privacy policy, of the platform or of a project, or the platform's project agreement. Its versions are `major.revision`: a **major** needs accepting again, a **revision** doesn't. A published version never changes.
_Avoid_: ToS

**Translation**:
A version's text in a language other than Portuguese. All of a version's languages are published together, every version has Portuguese, and Portuguese prevails. An acceptance keeps the one that was read.

**Draft**:
A project's legal document in progress, one per document. It can be scheduled for a day. Only the project's owner and admins see it.

**Withdrawal**:
Taking back a major before it takes effect. Its text stays public and its number is never used again.

**Notice**:
An email about a major to everyone it concerns, tracked per person: an **announcement** when it's published, a **reminder** 5 days before it takes effect to who hasn't accepted it.
_Avoid_: notification (that one is in-app)

**Project agreement**:
The platform's agreement with whoever owns a project. One acceptance covers every project the person owns. An organization's projects are its owner's.

**Closed project**:
A project nobody can sign in to, because its owner is late in accepting the project agreement. Its people can still take their data and leave, with a **data access token**.
_Avoid_: blocked, suspended

**Erasure**:
Deleting data for good, 30 days after an account was closed or a project or organization was deleted. Until then a deleted project is only hidden. Records with a period of their own stay.
_Avoid_: purge (that one is of the edge cache, or of accounts)

**Legal identity**:
The legal name and tax id (CPF or CNPJ) of who answers for a project. Only the project's owner sees it, masked.

**Verified project**:
A project that meets every requirement: domain, terms, privacy policy, legal identity, support email, data protection contact and project agreement. Nobody approves it. A verified domain is only one of them.

**User limit**:
How many people a project that isn't verified takes, 50. Whoever has an account always signs in.

**Grace**:
The time a project goes without the user limit though it isn't verified: 60 days for the ones from before the limit, 30 when a verified one loses a requirement. A failing domain has a shorter one of its own.

**Data protection contact**:
Whom a project's users ask about their data. It's public with the project's privacy policy.

**Ownership transfer**:
A project, or an organization with projects, offered to a new owner. Nothing changes until they accept it, with the project agreement.

**Directory**:
The public list of active projects, with only their public fields.

**Acceptance**:
The record that a person ticked the box for one version of a legal document. Using the product is never an acceptance. It outlives the account.

**API key**:
A long-lived secret that a project's service, machine or user calls an API with, instead of signing in. It acts as the actor it was made for, and can do no more than that actor.

**Action token**:
A single-use link token, like the one in a verify or reset email.

**Signing keys**:
Every project, and the platform, always has a signing key. It rotates on its own, and a new project gets one when it's created.

## Univents

**Event**:
Something people attend. Its members are an owner, an admin or staff.

**Edition**:
One run of an event, with its own dates and registration window.

**Program**:
The schedule of an edition. Staff are assigned to programs to mark attendance, and attendance earns certificates.

**Check-in**:
A record that someone arrived at an edition. Any staff can make one, and one is enough for the edition's certificate.

**Ticket type, product, product variant**:
What people can buy at an edition. Each person holds at most one active ticket per edition.

**Purchase**:
An order at an edition. Its items stay reserved until the payment confirms, or expire if it doesn't.
_Avoid_: order

**Donation**:
A gift to an event. The donor picks the amount, at least R$ 1. It's not a purchase and reserves nothing.
_Avoid_: doação in code comments and docs

**Certificate**:
Proof of attendance, issued per edition or per program from a certificate template.
_Avoid_: certification

**Badge**:
A person's badge for an edition, with a QR code that opens their Univents profile. Its design comes from the edition's badge templates when it's shown, so a design change shows up everywhere at once.

**Signature request**:
A request, opened by a link, to sign a document.

Univents never reads IdentityX profiles. The apps fetch names and pictures from IdentityX's public profile route.

## Payssage

**Wallet**:
What owns payments: its intents, sellers and webhooks hang off it. Univents uses one wallet for every event, with a 5% fee. A wallet without a collector sells through our app, with no fee.

**Collector**:
A client's own app at a provider, like a MercadoPago app, saved on a wallet. The provider pays the wallet's cut to the app's owner, so sellers connect through it. A wallet can have several, with one on.

**Seller**:
A provider account a payment is split to, connected to a wallet through the provider's login. Each Univents event has its own seller.

**Intent**:
One payment attempt. Its status comes from the provider.
_Avoid_: payment, transaction

**Buyer**:
Who pays. Payssage passes what the app knows about them to the provider, and never saves it.
_Avoid_: payer, customer

**Cut**:
What the wallet's fee takes from a payment. Each intent keeps the fee it was made with, and what the provider really paid of it.
_Avoid_: marketplace fee, application fee

**Item**:
One line of an order, with its quantity and price. Payssage remembers what was in that order, and has no catalog.

**Refund**:
Money given back from a payment, by items, by value, or all that's left. A payment only becomes refunded when all of it was given back. Always asked for by a person or an app.

**Donation**:
Money someone gives with no order behind it. The wallet takes no cut, and reports keep it apart from sales.

**Group**:
What separates one event from another inside a wallet, by the app's own ID. It has a label for people to read, and its own totals. One level only.
_Avoid_: external group, the old name

**Invitation**:
An offer to join an organization, for whoever has an email address. Nobody is in until they accept.
_Avoid_: adding a member

**Transfer**:
An organization handed over to one of its members, or a wallet to an organization or a person. Nothing moves until they accept.

**Finance**:
An organization role that also refunds and reads reports, but changes nothing else.

**Audit log**:
Who did what, to what, when, from where, and if it worked. It only grows.
_Avoid_: history, which is about payments

**Notification**:
What a person should know about their wallets, in the app and by email. Not the same as a webhook, which is for apps.

**Dispute**:
A buyer asking their bank for the money back. It's opened, then won or lost by the seller, who answers on the provider's site.
_Avoid_: chargeback, except for a payment that was charged back, which is a lost one

**In review**:
A card the provider holds before deciding. Not the same as pending, which is a buyer who hasn't paid yet.

**Wallet key**:
What an app uses to reach one wallet, for payments and sellers. It belongs to the wallet, not to a person, and may refund only if it was allowed to.
_Avoid_: API key, which is IdentityX's

**Webhook endpoint**:
A tenant's URL that Payssage sends payment events to.

**Webhook delivery**:
One try at sending one event to one endpoint. The delivery row is the truth about whether it arrived.

**Test mode**:
A whole Payssage server for local development, CI and tests: every provider address is a fake. Never on in production.
_Avoid_: sandbox, which is about one wallet

**Sandbox**:
A wallet that moves no money, on any server, production included. Each wallet is either in sandbox or for real, and can be switched at any time.
_Avoid_: test mode, which is about a whole server

**Side**:
For real, or in sandbox. A wallet is on one side at a time, a seller can be connected on both, and a payment stays on the side it was made on.

**Fake provider**:
An HTTP server that answers like a provider's API, so Payssage's real provider code runs against it.
_Avoid_: mock

## Informd

**Organization**:
Who owns namespaces together. Its members are a member, an admin or an owner, and it doesn't exist for anyone else.

**Tag**:
A label on forms and responses, to filter by. It belongs to where the forms are, carries the app's own ID, and gives no access.

**Member**:
Someone with a role in an organization, a namespace, a group or a form: member, admin or owner. A role reaches everything inside, never what is around it. An organization's plain members only see the organization.

**Invitation**:
An offer to join an organization, a namespace, a group or a form, for whoever has an email address. Nobody is in until they accept.
_Avoid_: adding a member

**Form**:
Pages of questions that people answer.

**Draft**:
A form as its people are editing it, saved as a whole. Nobody else sees it.

**Version**:
What was published from a draft. It never changes, and people answer the newest one.
_Avoid_: revision, which is the number that goes up with every save of the draft

**Page**, **question**, **option**:
The parts of a form. Each keeps its ID from one version to the next, and that keeps its answers together.
_Avoid_: step, field

**Note**:
A text or a picture between questions. It asks nothing.

**Hidden field**:
A value that comes with the link and nobody is asked, like where it was shared. Whoever answers can change it.

**Path**:
A way out of a page that depends on an answer. It only goes forward.

**Respondent**:
Who answers a form. They need no role in it, and may be nobody we know. Not the same as a member.

**App key**:
What an app's server uses Informd with. It belongs to an organization, a namespace or a group, reaches only what is inside of it, and acts for no person.
_Avoid_: API key, token

**Transfer**:
An offer to hand an organization, a namespace, a group or a form over. Whoever gets it has to accept. Moving is not the same: it's for who manages both places.

**Webhook**:
Where an app hears of what happens to the forms of an organization, a namespace or a group. It gets IDs, and never an answer.

**Form session**:
What an app's server starts so one of its people can answer a form. It says who they are and what the app knows already, and makes one response.
_Avoid_: session on its own, which is a sign-in

**App user**:
Someone an app knows by its own ID. Informd takes the app's word for who they are.

**Private link**:
A link to answer a form. With an address it's one person's, and without one anybody who has it can use it.
_Avoid_: invitation, which is to join a form's people

**Anonymous form**:
A form that never says who answered, not even to its owner. It still tells if someone answered already.

**Response**:
One person's answers to one version of a form.

**Correction**:
What a response said before one of the form's people changed it, and who did. When whoever answered changes it, that's an edit, and nothing is kept.

## WSPR

**Secret**:
One named value a service reads as an environment variable. It belongs to an environment.

**WSPR project**:
What a set of secrets is for, usually one service, named `owner/slug`. It has nothing to do with an IdentityX project.

**Environment**:
A project's secrets for one place it runs, like `prod`. It has its own access, service keys and version, which goes up on every write.

**Owner**:
Who a WSPR project belongs to: a user, or later an organization. Its handle is unique across both.

**Super admin**:
The account created on the server that runs the install. It can't open other people's projects.

**Service key**:
The one secret a service keeps outside WSPR. It opens one environment, read only, and never leaves the service.
_Avoid_: API key, token

**Lookup value**:
What a service sends to find its bundle, derived from its service key. It can't open the bundle.

**Bundle**:
An environment's secrets at one version, encrypted for one service key.

**Root key**:
The key that encrypts everything WSPR stores. Whoever hosts WSPR holds it, and losing it loses every secret.

**Kept answer**:
The last bundle WSPR sent a service, kept in front of its API on Cloudflare so the service can start while WSPR sleeps or is down. Every write wipes them all.
_Avoid_: edge copy

## Code

**Backend**:
One of the five Go APIs. Each is its own process.
_Avoid_: service, microservice

**Feature**:
One slice of a backend, like `intents`. It's a folder in `internal/features/` with its routes in `spec.yml`, plus its operations and generated handlers, all in one package. It does something people ask for.

**Rule**:
The answer to "may this happen?": yes, or an error. It can read the database but never changes anything, and has no routes.
_Avoid_: policy

**Job**:
Work a backend does outside a request, because code queued it or because it's on a schedule. It belongs to one feature, or to none when it involves several.
_Avoid_: task

**Generated DB**:
`db.DB`, a backend's queries as Go methods, which `just gen` writes from `db/queries`. It joins the context's transaction and returns models and named errors.
_Avoid_: repo, repository

**Named error**:
A Go error for something a caller did wrong, like `errs.ErrProjectNotFound`. Code returns it and never picks an HTTP status. One mapper per backend turns it into a problem.

**Problem**:
An error as the caller sees it: an RFC 9457 JSON object, declared in the spec.

**Backend kit**:
`ts/kit/backend`, the code every backend starts from: the process from boot to shutdown. Shared pieces like Postgres or email are modules, and each backend wires the rest itself.

**Harness**:
`ts/kit/httpserver`, the HTTP layer the kit serves: middleware, telemetry, `/health`, the auth chains derived from the spec, and the problem writer.

**Job carrier**:
What moves background work. Locally it runs in the same process. On Cloudflare it goes through a queue and comes back to the container at `/_jobs`.

**Edge cache**:
Cloudflare's cache in front of each API. Only routes marked `x-cache: shared` are cached, and a write purges what it changed.

**Gateway**:
The front door of each API's Worker. It answers CORS and runs purges, and isn't cached.

**TS client**:
The TypeScript client generated from each backend's spec. It's plain functions, with no React or Solid in it.

**Adapter**:
The concrete thing behind an interface, like the MercadoPago provider.

## Releases

**Release tag**:
A tag like `payssage/v0.7.11` or `univents-ui/v0.10.6`. Pushing one runs every check, then deploys to production. Agents only push tags when explicitly asked to release.

**Hotfix tag**:
A release tag ending in `-hotfix.N`. It skips everything but the build and unit tests, for real emergencies only. The next normal release runs the full checks.

**Hooks**:
The local checks in `.husky/`: commit message and scope, a secret scan, lint and tests for what changed, and the branch name on push. Never skip them.

**Artifact**:
What a release builds once and deploys as is: an image for a backend, a Worker version for an app, an npm version for an SDK. Rolling back means deploying the previous one.
