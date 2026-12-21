// Package oauth_providers is the oauth providers feature: its repo, handlers
// and operations. Build wires it.
//
// The operations own everything about OAuth providers: the
// configured/enabled policy (CRUD, discovery), provider credential
// resolution, and the login flow (connect, callback, one-time login state,
// userinfo fetch, identity linking) at one interface. authn crosses it for
// the flow; handlers cross it for policy. Provider metadata and the HTTP
// client are injected at construction, so tests point both at a local
// server and never mutate a global registry.
package oauth_providers

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/features/tos"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"lib/crypto"
	"lib/oauth"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/telemetry"

	"golang.org/x/oauth2"
	"resty.dev/v3"
)

type Deps struct {
	Providers   ports.ProjectOAuthProvidersRepo
	LoginStates ports.OAuthLoginStatesRepo
	Projects    ports.ProjectRepo
	External    ports.ExternalIdentitiesRepo
	Actors      ports.ActorRepo
	Authz       *authz.Service
	// Tokens owns the JWT lifecycle; the callback crosses it to mint the
	// session pair for a signed-in actor.
	Tokens *tokens.Manager
	// Tos owns the terms documents and the consent ledger; connect gates
	// on it and first-time registrations pin the acceptance row through it.
	Tos *tos.Operations
	// Invitations backfills pending invitation notifications when a new
	// platform actor signs up via OAuth. Optional (nil-safe in unit tests).
	Invitations ports.InvitationBackfiller
	Audit       *audit.Log
	// Client and meta are the HTTP seam: the token exchange and userinfo
	// calls go through the injected resty client, and provider metadata
	// (endpoints, userinfo URL) comes from the injected registry.
	Client *resty.Client
	Meta   map[string]oauth.Provider
	// Tx opens the transactions multi-step writes run in; threaded
	// from boot, no package-level runner.
	Tx database.TxRunner
	// Vault seals the project client secrets and provider tokens at rest.
	Vault *crypto.Vault
	// PlatformCreds are IdentityX's own client credentials per provider,
	// used for logins with no project scope.
	PlatformCreds map[string]oauth.Credentials
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// platformCreds returns IdentityX's own credentials for a provider,
// ok=false when the provider is not configured.
func (o *Operations) platformCreds(provider string) (oauth.Credentials, bool) {
	creds := o.PlatformCreds[provider]
	return creds, creds.ClientID != "" && creds.ClientSecret != ""
}

// Callback completes an OAuth login: it validates the one-time state,
// exchanges the code for provider tokens, resolves or links the identity,
// and mints the session pair through the Token-lifecycle module. The whole
// flow — state lifecycle, provider resolution, userinfo fetch, identity
// linking — lives behind this interface.
func (o *Operations) Callback(ctx context.Context, provider, code, state string) (*models.UserTokensOutput, error) {
	loginState, err := o.LoginStates.GetByState(ctx, state)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errs.ErrOAuthStateNotFound
		}
		return nil, err
	}
	// The state is one-time-use: consume it regardless of the outcome so it
	// can never be replayed.
	err = o.LoginStates.DeleteState(ctx, loginState.ID)
	if err != nil {
		telemetry.Log().WarnContext(ctx, "failed to delete oauth login state", slog.String("state_id", loginState.ID.String()))
	}
	// A link flow's state only finishes at the link callback, bound to the
	// actor who started it; it never signs anyone in.
	if string(loginState.Provider) != provider || loginState.LinkActorID != nil {
		return nil, errs.ErrOAuthStateMismatch
	}
	if time.Now().After(loginState.ExpiresAt) {
		return nil, errs.ErrOAuthStateExpired
	}

	// From here on it's a login attempt in a known scope, so it's recorded
	// either way.
	event := audit.Event{
		Action:    models.AuditUserLogin,
		ProjectID: loginState.ProjectID,
		After:     audit.Fields{"method": provider},
	}
	actor, out, err := o.signIn(ctx, provider, code, loginState)
	if actor != nil {
		event.Target = &actor.ID
	}
	if err != nil {
		event.Failed = true
		o.Audit.Observe(ctx, event)
		return nil, err
	}
	event.Actor = event.Target
	o.Audit.Observe(ctx, event)
	return out, nil
}

// signIn finishes a login whose state checked out. On an error, actor is the
// account the login was for, when it got that far.
func (o *Operations) signIn(ctx context.Context, provider, code string, loginState *models.OAuthLoginState) (actor *models.Actor, out *models.UserTokensOutput, err error) {
	resolved, err := o.resolveLoginProvider(ctx, string(loginState.Provider), loginState.ProjectID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, nil, &errs.ProviderRemovedError{Provider: string(loginState.Provider)}
		}
		return nil, nil, err
	}

	fetched, err := o.fetchProviderAccount(ctx, provider, resolved.Creds, code)
	if err != nil {
		return nil, nil, err
	}
	info := fetched.info

	identity, err := o.External.GetByProviderAndSubject(ctx, provider, info.SubString(), loginState.ProjectID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, nil, err
	}
	if identity != nil {
		actor, err = o.updateExistingIdentity(ctx, provider, info, identity, fetched.encryptedAccess, fetched.encryptedRefresh, fetched.tokenExpiresAt, loginState.ProjectID)
		if err != nil {
			return &models.Actor{ID: identity.ActorID}, nil, err
		}
		out, err = o.Tokens.Mint(ctx, actor)
		return actor, out, err
	}

	// A disabled provider lets existing identities sign back in, but never
	// adds a new one: no sign-up, and no link to an existing account.
	if resolved.Disabled {
		return nil, nil, &errs.ProviderDisabledError{Provider: provider}
	}
	return o.signInNewIdentity(ctx, fetched, loginState)
}

// signInNewIdentity signs in a provider account no account has linked yet
// in the state's scope. One human account per email per scope (ADR-0027):
// an account that already holds the provider's email gets the provider
// linked instead of a second account being created; otherwise a new
// account signs up. It returns what signIn does.
func (o *Operations) signInNewIdentity(ctx context.Context, fetched *providerAccount, loginState *models.OAuthLoginState) (actor *models.Actor, out *models.UserTokensOutput, err error) {
	info := fetched.info
	existing, err := o.Actors.GetByEmail(ctx, info.Email, loginState.ProjectID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, nil, err
	}
	if existing != nil && existing.Type == models.HumanActorType {
		if !fetched.emailVerified {
			// The provider did not vouch for the address, so it proves
			// nothing about the account that holds it.
			return existing, nil, errs.ErrEmailTakenForScope
		}
		endedSessions, err := o.linkToExistingAccount(ctx, existing, fetched)
		if err != nil {
			return existing, nil, err
		}
		if endedSessions {
			out, err = o.Tokens.MintAfterSessionEnd(ctx, existing)
			return existing, out, err
		}
		out, err = o.Tokens.Mint(ctx, existing)
		return existing, out, err
	}

	actor, err = o.registerNewIdentity(ctx, fetched.provider, info, fetched.encryptedAccess, fetched.encryptedRefresh, fetched.tokenExpiresAt, loginState.ProjectID, loginState.TosVersion)
	if err != nil {
		return nil, nil, err
	}
	out, err = o.Tokens.Mint(ctx, actor)
	return actor, out, err
}

// providerAccount is what a code exchange learned about the provider
// account: its userinfo, whether the provider vouches for its email, and
// its provider tokens sealed for storage.
type providerAccount struct {
	provider         string
	info             *oauth.UserInfo
	emailVerified    bool
	encryptedAccess  string
	encryptedRefresh *string
	tokenExpiresAt   *time.Time
}

// identityRow is the external identity row for the account, linked to
// actorID.
func (p *providerAccount) identityRow(actorID uuid.UUID) models.ActorExternalIdentities {
	return models.ActorExternalIdentities{
		ActorID:               actorID,
		Provider:              models.OAuthProvider(p.provider),
		Subject:               p.info.SubString(),
		Email:                 &p.info.Email,
		EncryptedAccessToken:  &p.encryptedAccess,
		EncryptedRefreshToken: p.encryptedRefresh,
		TokenExpiresAt:        p.tokenExpiresAt,
	}
}

// fetchProviderAccount exchanges the code, reads the userinfo and seals the
// provider tokens.
func (o *Operations) fetchProviderAccount(ctx context.Context, provider string, creds oauth.Credentials, code string) (*providerAccount, error) {
	info, providerToken, verified, err := o.fetchUserInfo(ctx, provider, creds, code)
	if err != nil {
		return nil, err
	}
	out := &providerAccount{provider: provider, info: info, emailVerified: verified}
	out.encryptedAccess, err = o.Vault.EncryptPrivateKey([]byte(providerToken.AccessToken))
	if err != nil {
		return nil, err
	}
	if providerToken.RefreshToken != "" {
		e, err := o.Vault.EncryptPrivateKey([]byte(providerToken.RefreshToken))
		if err != nil {
			return nil, err
		}
		out.encryptedRefresh = &e
	}
	if !providerToken.Expiry.IsZero() {
		out.tokenExpiresAt = &providerToken.Expiry
	}
	return out, nil
}

// linkToExistingAccount attaches a first-seen provider account to the
// human account that already holds its email, so the caller signs in to
// it. It keeps the deactivation rules of a sign-in: past the 30-day grace
// window it is refused like a wrong password, within it the account and its
// paused personal projects come back.
//
// An account whose email was never verified was registered with a password
// nobody proved: anyone could have pre-registered the address. The provider
// just proved it, so the unproven password is removed, the account marked
// verified, and every session it had ends (endedSessions true): the owner
// then sets a fresh password through the password-setup gate. A verified
// account keeps its password and sessions.
func (o *Operations) linkToExistingAccount(ctx context.Context, actor *models.Actor, account *providerAccount) (endedSessions bool, err error) {
	if actor.DeactivatedAt != nil && time.Since(*actor.DeactivatedAt) >= models.AccountDeactivationGraceWindow {
		return false, errs.ErrInvalidCredentials
	}
	reactivate := actor.DeactivatedAt != nil
	unverified := actor.VerifiedAt == nil
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if reactivate {
			err := o.Actors.Reactivate(ctx, actor.ID)
			if err != nil {
				return err
			}
			if actor.ProjectID == nil {
				err = o.Projects.ReactivatePersonalByOwner(ctx, actor.ID)
				if err != nil {
					return err
				}
			}
		}
		if unverified {
			err := o.Actors.ClearPasswordAndVerify(ctx, actor.ID)
			if err != nil {
				return err
			}
			err = o.Tokens.EndSessions(ctx, actor, "oauth_email_proven")
			if err != nil {
				return err
			}
		}
		_, err := o.External.Create(ctx, account.identityRow(actor.ID))
		return err
	})
	if err != nil {
		return false, err
	}

	o.Audit.Observe(ctx, identityEvent(models.AuditUserIdentityLinked, actor, account.provider))
	if reactivate {
		actor.DeactivatedAt = nil
		httpcache.Purge(ctx, cachetags.Profile(actor.ID), cachetags.ProfilesByHandle)
		o.Audit.Observe(ctx, audit.ByUser(models.AuditUserReactivated, actor))
	}
	if unverified {
		actor.PasswordHash = nil
		actor.VerifiedAt = new(time.Now())
		// Verification is what backfills a platform actor's pending
		// invitations (as verify-email and an OAuth sign-up do).
		o.backfillInvitations(ctx, actor)
	}
	o.stampTosUse(ctx, actor)
	return unverified, nil
}

// identityEvent is a provider linked to, or unlinked from, the actor's own
// account.
func identityEvent(action models.AuditAction, actor *models.Actor, provider string) audit.Event {
	event := audit.ByUser(action, actor)
	event.After = audit.Fields{"provider": provider}
	return event
}

// backfillInvitations delivers the pending invitation notifications of a
// platform actor that just proved its email. Never blocks the sign-in.
func (o *Operations) backfillInvitations(ctx context.Context, actor *models.Actor) {
	if actor.ProjectID != nil || o.Invitations == nil || actor.Email == nil {
		return
	}
	err := o.Invitations.BackfillNotificationsForActor(ctx, actor.ID, *actor.Email)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to backfill invitation notifications on oauth sign-in",
			slog.String("actor_id", actor.ID.String()),
			telemetry.Err(err),
		)
	}
}

// stampTosUse records the continued-use consent of a project actor signing
// in (no-op before a version's effective date or when already accepted).
// Never blocks the sign-in.
func (o *Operations) stampTosUse(ctx context.Context, actor *models.Actor) {
	if o.Tos == nil {
		return
	}
	err := o.Tos.StampUse(ctx, actor.ID, actor.ProjectID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to stamp tos continued-use acceptance",
			slog.String("actor_id", actor.ID.String()),
			slog.Any("project_id", actor.ProjectID),
			telemetry.Err(err),
		)
	}
}

// Connect starts an OAuth login: it resolves the scope's provider
// credentials, records a one-time login state, and returns the provider's
// authorization URL for the caller to redirect to. Provider policy lives
// in this module, so this is the flow's only contact with "is this
// provider configured/enabled".
//
// acceptedTos is the clickwrap consent flag: a project with terms only
// starts flows whose caller agreed to them, so the consent screen precedes
// the provider redirect (the callback itself has no UI to ask in).
func (o *Operations) Connect(ctx context.Context, provider string, projectID *uuid.UUID, acceptedTos bool) (string, error) {
	p, ok := o.Meta[provider]
	if !ok {
		return "", &errs.UnsupportedProviderError{Provider: provider}
	}

	// tosVersion is the version the caller agreed to: the callback registers
	// a new identity only while it is still current.
	var tosVersion *int
	if projectID != nil {
		// The project must exist before its provider row can resolve; a
		// missing project surfaces as not-found, not as a misconfigured row.
		_, err := o.Projects.GetByID(ctx, *projectID)
		if err != nil {
			return "", err
		}
	}
	current, hasTos, err := o.Tos.CurrentTos(ctx, projectID)
	if err != nil {
		return "", err
	}
	if hasTos && !acceptedTos {
		return "", errs.ErrTermsNotAccepted
	}
	if hasTos {
		tosVersion = &current.Version
	}

	resolved, err := o.resolveLoginProvider(ctx, provider, projectID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return "", &errs.ProviderNotConfiguredError{Provider: provider, ForProject: true}
		}
		return "", err
	}

	state, err := o.createLoginState(ctx, provider, projectID, tosVersion, nil)
	if err != nil {
		return "", err
	}

	return p.Config(resolved.Creds).AuthCodeURL(state), nil
}

func (o *Operations) CreateProjectOAuthProvider(ctx context.Context, payload models.CreateOAuthProviderInput) (*models.ProjectOAuthProviders, error) {
	err := o.Authz.CheckProject(ctx, payload.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}

	encryptedSecret, err := o.Vault.EncryptPrivateKey([]byte(payload.ClientSecret))
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "encrypt oauth client secret", telemetry.Err(err))
		return nil, err
	}

	created, err := o.Providers.Create(ctx, models.ProjectOAuthProviders{
		ProjectID:             payload.ProjectID,
		Provider:              payload.Provider,
		ClientID:              payload.ClientID,
		EncryptedClientSecret: encryptedSecret,
		CallbackURL:           payload.CallbackURL,
		Enabled:               true,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.OAuthProviders(&payload.ProjectID))
	event := providerEvent(models.AuditOAuthProviderCreated, created)
	event.After = providerFields(created)
	o.Audit.Observe(ctx, event)
	return created, nil
}

func providerEvent(action models.AuditAction, row *models.ProjectOAuthProviders) audit.Event {
	return audit.Event{Action: action, Target: &row.ID, ProjectID: &row.ProjectID}
}

// providerFields is a provider's configuration as the audit log compares
// it. The client secret isn't an allowed field, so an entry only says that
// it changed.
func providerFields(row *models.ProjectOAuthProviders) audit.Fields {
	return audit.Fields{
		"provider":      row.Provider,
		"client_id":     row.ClientID,
		"client_secret": row.EncryptedClientSecret,
		"callback_url":  row.CallbackURL,
	}
}

func (o *Operations) DeleteOAuthProvider(ctx context.Context, oauthProviderID uuid.UUID) error {
	row, err := o.Providers.GetByID(ctx, oauthProviderID)
	if err != nil {
		return err
	}
	err = o.requireProjectAdmin(ctx, row.ProjectID)
	if err != nil {
		return err
	}
	err = o.Providers.Delete(ctx, oauthProviderID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.OAuthProviders(&row.ProjectID))
	event := providerEvent(models.AuditOAuthProviderDeleted, row)
	event.Before = providerFields(row)
	o.Audit.Observe(ctx, event)
	return nil
}

// providerOrder keeps discovery output deterministic. The registry is a map;
// the login modal renders buttons in this order.
var providerOrder = []string{"google", "github"}

// ListEnabledProviders is the public discovery route: the providers a
// project (or IdentityX itself, when projectID is nil) currently accepts
// logins with. Disabled providers are hidden so the frontend modal never
// offers a login that would be rejected.
// GetOAuthProviders lists the providers the scope accepts logins with, one
// item each.
func (o *Operations) GetOAuthProviders(ctx context.Context, projectID *uuid.UUID) ([]models.OAuthProviderDiscoveryItem, error) {
	providers, err := o.ListEnabledProviders(ctx, projectID)
	if err != nil {
		return nil, err
	}
	items := make([]models.OAuthProviderDiscoveryItem, 0, len(providers))
	for _, p := range providers {
		items = append(items, models.OAuthProviderDiscoveryItem{Provider: p})
	}
	httpcache.Tag(ctx, cachetags.OAuthProviders(projectID))
	return items, nil
}

func (o *Operations) ListEnabledProviders(ctx context.Context, projectID *uuid.UUID) ([]models.OAuthProvider, error) {
	if projectID == nil {
		var out []models.OAuthProvider
		for _, name := range providerOrder {
			if _, ok := o.platformCreds(name); ok {
				out = append(out, models.OAuthProvider(name))
			}
		}
		return out, nil
	}

	_, err := o.Projects.GetByID(ctx, *projectID)
	if err != nil {
		return nil, err
	}

	rows, err := o.Providers.ListByProject(ctx, *projectID)
	if err != nil {
		return nil, err
	}
	var out []models.OAuthProvider
	for _, row := range rows {
		if row.Enabled {
			out = append(out, row.Provider)
		}
	}
	return out, nil
}

// requireProjectAdmin gates a write on the authenticated actor holding an
// admin or owner role in the provider's project. The caller is resolved
// by the Access-check module from the context identity.
func (o *Operations) requireProjectAdmin(ctx context.Context, projectID uuid.UUID) error {
	return o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
}

func (o *Operations) ListProjectOAuthProviders(ctx context.Context, projectID uuid.UUID) ([]models.ProjectOAuthProviders, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleMember)
	if err != nil {
		return nil, err
	}

	return o.Providers.ListByProject(ctx, projectID)
}

// LoginProvider is the resolved credential scope for one OAuth provider:
// the credentials a login flow exchanges codes with, plus whether the
// provider is disabled for new sign-ups.
type LoginProvider struct {
	Provider models.OAuthProvider
	Creds    oauth.Credentials
	Disabled bool
}

// resolveLoginProvider returns the credentials and enablement for one
// provider in a scope — the platform (projectID nil, env-configured) or a
// project's configured provider row. It is the single place the login flow
// learns whether a provider is configured and enabled: connect and callback
// consult it instead of reaching into the repo, so discovery
// (ListEnabledProviders) and the flow can never drift on enablement.
//
// A missing project row surfaces as NotFound — callers decide how to phrase
// it. Project existence itself is the caller's concern.
func (o *Operations) resolveLoginProvider(ctx context.Context, provider string, projectID *uuid.UUID) (LoginProvider, error) {
	if projectID == nil {
		creds, ok := o.platformCreds(provider)
		if !ok {
			return LoginProvider{}, &errs.ProviderNotConfiguredError{Provider: provider}
		}
		return LoginProvider{Provider: models.OAuthProvider(provider), Creds: creds}, nil
	}

	row, err := o.Providers.GetByProjectAndProvider(ctx, *projectID, models.OAuthProvider(provider))
	if err != nil {
		return LoginProvider{}, err
	}

	secret, err := o.Vault.DecryptPrivateKey(row.EncryptedClientSecret)
	if err != nil {
		return LoginProvider{}, err
	}

	return LoginProvider{
		Provider: models.OAuthProvider(provider),
		Creds: oauth.Credentials{
			ClientID:     row.ClientID,
			ClientSecret: string(secret),
			RedirectURL:  row.CallbackURL,
		},
		Disabled: !row.Enabled,
	}, nil
}

func (o *Operations) SetEnabled(ctx context.Context, id uuid.UUID, enabled bool) (*models.ProjectOAuthProviders, error) {
	row, err := o.Providers.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	err = o.requireProjectAdmin(ctx, row.ProjectID)
	if err != nil {
		return nil, err
	}

	wasEnabled := row.Enabled
	row, err = o.Providers.SetEnabled(ctx, id, enabled)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.OAuthProviders(&row.ProjectID))
	if enabled != wasEnabled {
		action := models.AuditOAuthProviderDisabled
		if enabled {
			action = models.AuditOAuthProviderEnabled
		}
		event := providerEvent(action, row)
		event.After = audit.Fields{"provider": row.Provider}
		o.Audit.Observe(ctx, event)
	}
	return row, nil
}

func (o *Operations) UpdateOAuthProvider(ctx context.Context, payload models.UpdateOAuthProviderInput) (*models.ProjectOAuthProviders, error) {
	row, err := o.Providers.GetByID(ctx, payload.OAuthProviderID)
	if err != nil {
		return nil, err
	}
	err = o.requireProjectAdmin(ctx, row.ProjectID)
	if err != nil {
		return nil, err
	}

	before := providerFields(row)
	// One transaction, so an update that fails halfway changes nothing and
	// needs no entry.
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if payload.ClientID != nil {
			row, err = o.Providers.UpdateClientID(ctx, payload.OAuthProviderID, *payload.ClientID)
			if err != nil {
				return err
			}
		}
		if payload.ClientSecret != nil {
			encryptedSecret, err := o.Vault.EncryptPrivateKey([]byte(*payload.ClientSecret))
			if err != nil {
				telemetry.Log().ErrorContext(ctx, "encrypt oauth client secret", telemetry.Err(err))
				return err
			}
			row, err = o.Providers.UpdateClientSecret(ctx, payload.OAuthProviderID, encryptedSecret)
			if err != nil {
				return err
			}
		}
		if payload.CallbackURL != nil {
			row, err = o.Providers.UpdateCallbackURL(ctx, payload.OAuthProviderID, *payload.CallbackURL)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	httpcache.Purge(ctx, cachetags.OAuthProviders(&row.ProjectID))
	event := providerEvent(models.AuditOAuthProviderUpdated, row)
	event.Before, event.After = before, providerFields(row)
	o.Audit.Observe(ctx, event)
	return row, nil
}

// oauthStateTTL bounds how long a connect attempt stays valid. It must
// outlive the provider consent round trip; it is deliberately short.
const oauthStateTTL = 10 * time.Minute

// createLoginState records the connect attempt and returns the opaque state
// token the provider will hand back on the callback. Deleted there.
// linkActorID binds a link flow to the actor who started it (nil for a
// sign-in).
func (o *Operations) createLoginState(ctx context.Context, provider string, projectID *uuid.UUID, tosVersion *int, linkActorID *uuid.UUID) (string, error) {
	token, err := newStateToken()
	if err != nil {
		return "", err
	}
	_, err = o.LoginStates.CreateState(ctx, models.OAuthLoginState{
		State:       token,
		Provider:    models.OAuthProvider(provider),
		ProjectID:   projectID,
		TosVersion:  tosVersion,
		LinkActorID: linkActorID,
		ExpiresAt:   time.Now().Add(oauthStateTTL),
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func newStateToken() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// updateExistingIdentity refreshes the stored provider tokens of an already
// linked identity and returns its actor. Allowed even when the provider is
// disabled — the user already has an account. The project keeps the update
// scoped: only the identity row whose actor lives in that project is touched.
func (o *Operations) updateExistingIdentity(
	ctx context.Context,
	provider string,
	info *oauth.UserInfo,
	identity *models.ActorExternalIdentities,
	encryptedAccess string,
	encryptedRefresh *string,
	tokenExpiresAt *time.Time,
	projectID *uuid.UUID,
) (*models.Actor, error) {
	actor, err := o.Actors.GetByID(ctx, identity.ActorID)
	if err != nil {
		return nil, err
	}
	tokenUpdate := models.ActorExternalIdentities{
		Provider:              models.OAuthProvider(provider),
		Subject:               info.SubString(),
		EncryptedAccessToken:  &encryptedAccess,
		EncryptedRefreshToken: encryptedRefresh,
		TokenExpiresAt:        tokenExpiresAt,
	}
	if actor.DeactivatedAt != nil {
		err = o.reactivateOAuthActor(ctx, actor, tokenUpdate, projectID)
		if err != nil {
			return nil, err
		}
	} else {
		_, err = o.External.UpdateTokens(ctx, tokenUpdate, projectID)
		if err != nil {
			return nil, err
		}
	}
	// An existing identity signing in is continued use: after a version's
	// effective date the first login records the ledger row (no-op inside
	// the notice window or when already accepted). Never blocks the login.
	o.stampTosUse(ctx, actor)
	return actor, nil
}

func (o *Operations) reactivateOAuthActor(
	ctx context.Context,
	actor *models.Actor,
	tokenUpdate models.ActorExternalIdentities,
	projectID *uuid.UUID,
) error {
	if time.Since(*actor.DeactivatedAt) >= models.AccountDeactivationGraceWindow {
		return errs.ErrInvalidCredentials
	}
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Actors.Reactivate(ctx, actor.ID)
		if err != nil {
			return err
		}
		if actor.ProjectID == nil {
			err = o.Projects.ReactivatePersonalByOwner(ctx, actor.ID)
			if err != nil {
				return err
			}
		}
		_, err = o.External.UpdateTokens(ctx, tokenUpdate, projectID)
		return err
	})
	if err != nil {
		return err
	}
	actor.DeactivatedAt = nil
	httpcache.Purge(ctx, cachetags.Profile(actor.ID), cachetags.ProfilesByHandle)
	o.Audit.Observe(ctx, audit.ByUser(models.AuditUserReactivated, actor))
	return nil
}

// registerNewIdentity creates the actor and its external identity for a
// first-time OAuth login. When the flow was started from a project, the new
// actor is scoped to that project so its tokens carry the project id.
//
// seenTos is the ToS version current at connect, the one the user agreed
// to. If an admin published a new version before the callback, the
// registration is refused with ErrTermsNotAccepted, as at connect, so the
// front asks for consent again instead of the ledger recording a version
// the user never saw.
func (o *Operations) registerNewIdentity(
	ctx context.Context,
	provider string,
	info *oauth.UserInfo,
	encryptedAccess string,
	encryptedRefresh *string,
	tokenExpiresAt *time.Time,
	projectID *uuid.UUID,
	seenTos *int,
) (*models.Actor, error) {
	// The account, its external identity, and its consent row commit
	// together: a compliance artifact must never exist without the ledger
	// entry that proves it. A failure rolls back everything and the
	// callback surfaces the error — no half-registered actor.
	var actor *models.Actor
	var txErr error
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		actor, txErr = o.Actors.Register(ctx, models.Actor{
			ProjectID:  projectID,
			AuthMethod: models.AuthMethod(provider),
			Email:      &info.Email,
			Type:       models.HumanActorType,
			// The provider already verified the email (Google/GitHub), so the
			// account ships verified and never needs the verify link.
			VerifiedAt: new(time.Now()),
		})
		if txErr != nil {
			return txErr
		}
		_, txErr = o.External.Create(ctx, models.ActorExternalIdentities{
			ActorID:               actor.ID,
			Provider:              models.OAuthProvider(provider),
			Subject:               info.SubString(),
			Email:                 &info.Email,
			EncryptedAccessToken:  &encryptedAccess,
			EncryptedRefreshToken: encryptedRefresh,
			TokenExpiresAt:        tokenExpiresAt,
		})
		if txErr != nil {
			return txErr
		}
		currentTos, hasTos, tosErr := o.Tos.CurrentTos(ctx, projectID)
		if tosErr != nil {
			return tosErr
		}
		if hasTos && (seenTos == nil || *seenTos != currentTos.Version) {
			return errs.ErrTermsNotAccepted
		}
		return o.Tos.BindRegistration(ctx, actor.ID, projectID, currentTos)
	})
	if err != nil {
		return nil, err
	}
	event := audit.ByUser(models.AuditUserSignedUp, actor)
	event.After = audit.Fields{"method": provider}
	o.Audit.Observe(ctx, event)
	o.backfillInvitations(ctx, actor)
	return actor, nil
}

// fetchUserInfo exchanges the authorization code with the scope's
// credentials and resolves the provider's userinfo. The code exchange and
// the userinfo call both go through the injected client, so tests point it
// at a local server instead of touching the network.
//
// verified says whether the provider vouches for the email. Google says so
// in verified_email (an absent field counts as verified); GitHub only
// shows a verified address as the public email, and the fallback below
// takes only the verified primary one.
func (o *Operations) fetchUserInfo(ctx context.Context, provider string, creds oauth.Credentials, code string) (info *oauth.UserInfo, token *oauth2.Token, verified bool, err error) {
	p, ok := o.Meta[provider]
	if !ok {
		return nil, nil, false, &errs.UnsupportedProviderError{Provider: provider}
	}

	cfg := p.Config(creds)
	exchangeCtx := context.WithValue(ctx, oauth2.HTTPClient, o.Client.Client())
	providerToken, err := cfg.Exchange(exchangeCtx, code)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "oauth code exchange failed", telemetry.Err(err))
		return nil, nil, false, errs.ErrOAuthCodeExchange
	}
	if providerToken == nil {
		return nil, nil, false, errs.ErrOAuthEmptyToken
	}

	resp, err := o.Client.R().SetContext(ctx).
		SetHeader("Authorization", "Bearer "+providerToken.AccessToken).
		Get(p.Userinfo)
	if err != nil {
		return nil, nil, false, err
	}
	if resp.IsStatusFailure() {
		return nil, nil, false, errs.ErrOAuthUserinfo
	}

	var parsed struct {
		oauth.UserInfo

		VerifiedEmail *bool `json:"verified_email"`
	}
	err = json.Unmarshal(resp.Bytes(), &parsed)
	if err != nil {
		return nil, nil, false, err
	}
	info = &parsed.UserInfo
	verified = parsed.VerifiedEmail == nil || *parsed.VerifiedEmail

	if info.SubString() == "" {
		return nil, nil, false, errs.ErrOAuthIncompleteUserinfo
	}

	if info.Email == "" && provider == "github" {
		info.Email, err = o.fetchGitHubEmail(ctx, providerToken.AccessToken)
		if err != nil {
			return nil, nil, false, err
		}
		verified = true
	}

	if info.Email == "" {
		return nil, nil, false, errs.ErrOAuthIncompleteUserinfo
	}
	info.Email = strings.TrimSpace(strings.ToLower(info.Email))

	return info, providerToken, verified, nil
}

// fetchGitHubEmail resolves a GitHub user's verified primary email. GitHub
// does not include email in the userinfo payload, so it must be fetched
// separately; it uses the same injected client as the rest of the flow.
func (o *Operations) fetchGitHubEmail(ctx context.Context, accessToken string) (string, error) {
	resp, err := o.Client.R().SetContext(ctx).
		SetHeader("Authorization", "Bearer "+accessToken).
		SetHeader("Accept", "application/vnd.github+json").
		Get("https://api.github.com/user/emails")
	if err != nil {
		return "", fmt.Errorf("%w: %w", errs.ErrOAuthGitHubEmail, err)
	}
	if resp.IsStatusFailure() {
		return "", errs.ErrOAuthGitHubEmail
	}
	var emails []oauth.GitHubEmail
	err = json.Unmarshal(resp.Bytes(), &emails)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errs.ErrOAuthGitHubEmail, err)
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			return e.Email, nil
		}
	}
	return "", fmt.Errorf("%w: no verified primary email found", errs.ErrOAuthGitHubEmail)
}

// EnableOAuthProvider turns a project's provider on.
func (o *Operations) EnableOAuthProvider(ctx context.Context, oauthProviderID uuid.UUID) (*models.ProjectOAuthProviders, error) {
	return o.SetEnabled(ctx, oauthProviderID, true)
}

// DisableOAuthProvider turns a project's provider off.
func (o *Operations) DisableOAuthProvider(ctx context.Context, oauthProviderID uuid.UUID) (*models.ProjectOAuthProviders, error) {
	return o.SetEnabled(ctx, oauthProviderID, false)
}

// GetOAuthCallback finishes a provider login. The provider sends code and
// state back as query parameters, so a missing one is the caller's error.
func (o *Operations) GetOAuthCallback(ctx context.Context, provider, code, state string) (*models.UserTokensOutput, error) {
	if code == "" {
		return nil, errs.ErrMissingOAuthCode
	}
	if state == "" {
		return nil, errs.ErrMissingOAuthState
	}
	return o.Callback(ctx, provider, code, state)
}

// GetOAuthConnect starts a provider login and returns the provider's URL.
// Terms count as not accepted unless the caller says so.
func (o *Operations) GetOAuthConnect(ctx context.Context, provider string, projectID *uuid.UUID, acceptedTos *bool) (string, error) {
	return o.Connect(ctx, provider, projectID, acceptedTos != nil && *acceptedTos)
}
