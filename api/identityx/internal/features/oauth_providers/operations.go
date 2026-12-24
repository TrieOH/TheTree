package oauth_providers

import (
	"IdentityX/errs"
	"IdentityX/internal/accounts"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/sessiongate"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/tokens"
	"IdentityX/models"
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
	DB     *sqlc.DB
	Authz  *authz.Service
	Tokens *tokens.Manager
	Legal  *legal_documents.Operations
	// Gate refuses sign-ins and sign-ups to the banned, and to a closed
	// project. Nil lets everybody through.
	Gate          *sessiongate.Gate
	Invitations   accounts.InvitationBackfiller
	Audit         *audit.Log
	Client        *resty.Client
	Meta          map[string]oauth.Provider
	Tx            database.TxRunner
	Vault         *crypto.Vault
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

// GetOAuthCallback completes an OAuth login: it validates the one-time state,
// exchanges the code for provider tokens, resolves or links the identity,
// and mints the session pair through the Token-lifecycle module. The whole
// flow — state lifecycle, provider resolution, userinfo fetch, identity
// linking — lives behind this interface.
func (o *Operations) GetOAuthCallback(ctx context.Context, provider, code, state string) (*models.UserTokensOutput, error) {
	// The provider sends these back as query parameters, so a missing one is
	// the caller's error.
	if code == "" {
		return nil, errs.ErrMissingOAuthCode
	}
	if state == "" {
		return nil, errs.ErrMissingOAuthState
	}
	loginState, err := o.DB.GetOAuthLoginState(ctx, state)
	if err != nil {
		return nil, err
	}
	// The state is one-time-use: consume it regardless of the outcome so it
	// can never be replayed.
	err = o.DB.DeleteOAuthLoginState(ctx, loginState.ID)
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

	identity, err := o.DB.GetExternalIdentityByProviderAndSubject(ctx, sqlc.GetExternalIdentityByProviderAndSubjectParams{
		Provider:  models.OAuthProvider(provider),
		Subject:   fetched.info.SubString(),
		ProjectID: loginState.ProjectID,
	})
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, nil, err
	}
	if identity != nil {
		actor, err = o.signInExisting(ctx, fetched, identity.ActorID, loginState.ProjectID)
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
	existing, err := o.DB.GetActorByEmail(ctx, sqlc.GetActorByEmailParams{Email: fetched.info.Email, ProjectID: loginState.ProjectID})
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, nil, err
	}
	if existing != nil && existing.Type == models.HumanActorType {
		if !fetched.emailVerified {
			// The provider did not vouch for the address, so it proves
			// nothing about the account that holds it.
			return existing, nil, errs.ErrEmailTakenForScope
		}
		err = o.Gate.CheckSession(ctx, existing)
		if err != nil {
			return existing, nil, err
		}
		// Somebody banned must not come in through another person's account.
		err = o.Gate.CheckIdentity(ctx, loginState.ProjectID, fetched.provider, fetched.info.SubString(), nil)
		if err != nil {
			return existing, nil, err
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

	err = o.checkNewPerson(ctx, fetched, loginState.ProjectID)
	if err != nil {
		return nil, nil, err
	}
	actor, err = o.signUp(ctx, fetched, loginState.ProjectID)
	if err != nil {
		return nil, nil, err
	}
	out, err = o.Tokens.Mint(ctx, actor)
	return actor, out, err
}

// checkNewPerson refuses a sign-up to a closed project, or by somebody banned
// from the scope.
func (o *Operations) checkNewPerson(ctx context.Context, fetched *providerAccount, projectID *uuid.UUID) error {
	err := o.Gate.CheckSignUp(ctx, projectID)
	if err != nil {
		return err
	}
	if fetched.emailVerified {
		return o.Gate.CheckIdentity(ctx, projectID, fetched.provider, fetched.info.SubString(), &fetched.info.Email)
	}
	err = o.Gate.CheckIdentity(ctx, projectID, fetched.provider, fetched.info.SubString(), nil)
	if err != nil {
		return err
	}
	return o.Gate.CheckEmail(ctx, projectID, fetched.info.Email)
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

func (p *providerAccount) identityOf(actorID uuid.UUID) sqlc.CreateExternalIdentityParams {
	return sqlc.CreateExternalIdentityParams{
		ActorID:               actorID,
		Provider:              models.OAuthProvider(p.provider),
		Subject:               p.info.SubString(),
		Email:                 &p.info.Email,
		EncryptedAccessToken:  &p.encryptedAccess,
		EncryptedRefreshToken: p.encryptedRefresh,
		TokenExpiresAt:        p.tokenExpiresAt,
	}
}

// updateTokens refreshes the provider tokens of an identity already linked. The
// project keeps the update scoped: only the identity whose actor lives in it
// is touched.
func (o *Operations) updateTokens(ctx context.Context, account *providerAccount, projectID *uuid.UUID) error {
	_, err := o.DB.UpdateExternalIdentityTokens(ctx, sqlc.UpdateExternalIdentityTokensParams{
		Provider:              models.OAuthProvider(account.provider),
		Subject:               account.info.SubString(),
		EncryptedAccessToken:  &account.encryptedAccess,
		EncryptedRefreshToken: account.encryptedRefresh,
		TokenExpiresAt:        account.tokenExpiresAt,
		ProjectID:             projectID,
	})
	return err
}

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
	if accounts.Gone(actor) {
		return false, errs.ErrInvalidCredentials
	}
	reactivate := actor.DeactivatedAt != nil
	unverified := actor.VerifiedAt == nil
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if reactivate {
			err := accounts.Reactivate(ctx, o.DB, actor)
			if err != nil {
				return err
			}
		}
		if unverified {
			err := o.DB.ClearActorPasswordAndVerify(ctx, actor.ID)
			if err != nil {
				return err
			}
			// Whoever pre-registered the address ticked the boxes, not its
			// owner, who accepts at set-password.
			err = o.Legal.Disown(ctx, actor.ID)
			if err != nil {
				return err
			}
			err = o.Tokens.EndSessions(ctx, actor, "oauth_email_proven")
			if err != nil {
				return err
			}
		}
		_, err := o.DB.CreateExternalIdentity(ctx, account.identityOf(actor.ID))
		return err
	})
	if err != nil {
		return false, err
	}

	o.Audit.Observe(ctx, identityEvent(models.AuditUserIdentityLinked, actor, account.provider))
	if reactivate {
		accounts.Reactivated(ctx, actor)
		o.Audit.Observe(ctx, audit.ByUser(models.AuditUserReactivated, actor))
	}
	if unverified {
		actor.PasswordHash = nil
		actor.VerifiedAt = new(time.Now())
		// Verification is what backfills a platform actor's pending
		// invitations (as verify-email and an OAuth sign-up do).
		accounts.Verified(ctx, o.Invitations, actor)
	}
	return unverified, nil
}

// identityEvent is a provider linked to, or unlinked from, the actor's own
// account.
func identityEvent(action models.AuditAction, actor *models.Actor, provider string) audit.Event {
	event := audit.ByUser(action, actor)
	event.After = audit.Fields{"provider": provider}
	return event
}

// GetOAuthConnect starts an OAuth login: it checks provider configuration, records a
// one-time login state, and returns the provider's authorization URL. Disabled
// providers are allowed through here so existing linked identities can still
// sign in; GetOAuthCallback rejects new sign-ups/links on disabled providers.
//
// It asks for no legal document: a new account accepts them at
// set-password.
func (o *Operations) GetOAuthConnect(ctx context.Context, provider string, projectID *uuid.UUID) (string, error) {
	p, ok := o.Meta[provider]
	if !ok {
		return "", &errs.UnsupportedProviderError{Provider: provider}
	}

	if projectID != nil {
		// The project must exist before its provider row can resolve; a
		// missing project surfaces as not-found, not as a misconfigured row.
		_, err := o.DB.GetProjectByID(ctx, *projectID)
		if err != nil {
			return "", err
		}
	}
	resolved, err := o.resolveLoginProvider(ctx, provider, projectID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return "", &errs.ProviderNotConfiguredError{Provider: provider, ForProject: true}
		}
		return "", err
	}

	state, err := o.createLoginState(ctx, provider, projectID, nil)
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

	created, err := o.DB.CreateProjectOAuthProvider(ctx, sqlc.CreateProjectOAuthProviderParams{
		ProjectID:             payload.ProjectID,
		Provider:              payload.Provider,
		ClientID:              payload.ClientID,
		EncryptedClientSecret: encryptedSecret,
		CallbackUrl:           payload.CallbackURL,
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
	row, err := o.DB.GetProjectOAuthProvider(ctx, oauthProviderID)
	if err != nil {
		return err
	}
	err = o.Authz.CheckProject(ctx, row.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	err = o.DB.DeleteProjectOAuthProvider(ctx, oauthProviderID)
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

// GetOAuthProviders is the public discovery route: returns the enabled
// providers for a project (or the platform when projectID is nil). Disabled
// providers are hidden so login UIs don't offer new sign-ups that the callback
// would reject.
func (o *Operations) GetOAuthProviders(ctx context.Context, projectID *uuid.UUID) ([]models.OAuthProviderDiscoveryItem, error) {
	httpcache.Tag(ctx, cachetags.OAuthProviders(projectID))
	items := []models.OAuthProviderDiscoveryItem{}
	if projectID == nil {
		for _, name := range providerOrder {
			if _, ok := o.platformCreds(name); ok {
				items = append(items, models.OAuthProviderDiscoveryItem{Provider: models.OAuthProvider(name)})
			}
		}
		return items, nil
	}

	_, err := o.DB.GetProjectByID(ctx, *projectID)
	if err != nil {
		return nil, err
	}
	rows, err := o.DB.ListProjectOAuthProviders(ctx, *projectID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.Enabled {
			items = append(items, models.OAuthProviderDiscoveryItem{Provider: row.Provider})
		}
	}
	return items, nil
}

func (o *Operations) ListProjectOAuthProviders(ctx context.Context, projectID uuid.UUID) ([]models.ProjectOAuthProviders, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleMember)
	if err != nil {
		return nil, err
	}

	return o.DB.ListProjectOAuthProviders(ctx, projectID)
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
// (GetOAuthProviders) and the flow can never drift on enablement.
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

	row, err := o.DB.GetProjectOAuthProviderByProjectAndProvider(ctx, sqlc.GetProjectOAuthProviderByProjectAndProviderParams{
		ProjectID: *projectID,
		Provider:  models.OAuthProvider(provider),
	})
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

func (o *Operations) setEnabled(ctx context.Context, id uuid.UUID, enabled bool) (*models.ProjectOAuthProviders, error) {
	row, err := o.DB.GetProjectOAuthProvider(ctx, id)
	if err != nil {
		return nil, err
	}
	err = o.Authz.CheckProject(ctx, row.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}

	wasEnabled := row.Enabled
	row, err = o.DB.SetProjectOAuthProviderEnabled(ctx, sqlc.SetProjectOAuthProviderEnabledParams{ID: id, Enabled: enabled})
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
	row, err := o.DB.GetProjectOAuthProvider(ctx, payload.OAuthProviderID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.CheckProject(ctx, row.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}

	before := providerFields(row)
	// One transaction, so an update that fails halfway changes nothing and
	// needs no entry.
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if payload.ClientID != nil {
			row, err = o.DB.UpdateProjectOAuthProviderClientID(ctx, sqlc.UpdateProjectOAuthProviderClientIDParams{ID: payload.OAuthProviderID, ClientID: *payload.ClientID})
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
			row, err = o.DB.UpdateProjectOAuthProviderClientSecret(ctx, sqlc.UpdateProjectOAuthProviderClientSecretParams{
				ID:                    payload.OAuthProviderID,
				EncryptedClientSecret: encryptedSecret,
			})
			if err != nil {
				return err
			}
		}
		if payload.CallbackURL != nil {
			row, err = o.DB.UpdateProjectOAuthProviderCallbackURL(ctx, sqlc.UpdateProjectOAuthProviderCallbackURLParams{
				ID:          payload.OAuthProviderID,
				CallbackUrl: *payload.CallbackURL,
			})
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
func (o *Operations) createLoginState(ctx context.Context, provider string, projectID *uuid.UUID, linkActorID *uuid.UUID) (string, error) {
	token, err := newStateToken()
	if err != nil {
		return "", err
	}
	_, err = o.DB.CreateOAuthLoginState(ctx, sqlc.CreateOAuthLoginStateParams{
		State:       token,
		Provider:    models.OAuthProvider(provider),
		ProjectID:   projectID,
		ExpiresAt:   time.Now().Add(oauthStateTTL),
		LinkActorID: linkActorID,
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

// signInExisting refreshes the stored provider tokens of an already linked
// identity and returns its actor, coming back when it was deactivated.
// Allowed even when the provider is disabled: the user already has an account.
func (o *Operations) signInExisting(ctx context.Context, account *providerAccount, actorID uuid.UUID, projectID *uuid.UUID) (*models.Actor, error) {
	actor, err := o.DB.GetActorByID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if accounts.Gone(actor) {
		return nil, errs.ErrInvalidCredentials
	}
	// Before the sign-in brings a deactivated account back.
	err = o.Gate.CheckSession(ctx, actor)
	if err != nil {
		return nil, err
	}
	if actor.DeactivatedAt == nil {
		err = o.updateTokens(ctx, account, projectID)
	} else {
		err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
			err := accounts.Reactivate(ctx, o.DB, actor)
			if err != nil {
				return err
			}
			return o.updateTokens(ctx, account, projectID)
		})
		if err == nil {
			accounts.Reactivated(ctx, actor)
			o.Audit.Observe(ctx, audit.ByUser(models.AuditUserReactivated, actor))
		}
	}
	if err != nil {
		return nil, err
	}
	return actor, nil
}

// signUp creates the actor and its external identity for a first-time OAuth
// login. When the flow was started from a project, the new actor is scoped to
// that project so its tokens carry the project id.
func (o *Operations) signUp(ctx context.Context, account *providerAccount, projectID *uuid.UUID) (*models.Actor, error) {
	// The account and its external identity commit together: no
	// half-registered actor.
	var actor *models.Actor
	var place sessiongate.Place
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		place, err = o.Gate.TakePlace(ctx, projectID)
		if err != nil {
			return err
		}
		actor, err = o.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
			ProjectID:  projectID,
			AuthMethod: models.AuthMethod(account.provider),
			Email:      &account.info.Email,
			Type:       models.HumanActorType,
			VerifiedAt: new(time.Now()),
		})
		if err != nil {
			return err
		}
		_, err = o.DB.CreateExternalIdentity(ctx, account.identityOf(actor.ID))
		return err
	})
	if err != nil {
		return nil, err
	}
	event := audit.ByUser(models.AuditUserSignedUp, actor)
	event.After = audit.Fields{"method": account.provider}
	o.Audit.Observe(ctx, event)
	place.Taken(ctx)
	accounts.Verified(ctx, o.Invitations, actor)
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

// fetchGitHubEmail is the fallback for GitHub users with private emails
// (omitted from /user); returns the verified primary address.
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

func (o *Operations) EnableOAuthProvider(ctx context.Context, oauthProviderID uuid.UUID) (*models.ProjectOAuthProviders, error) {
	return o.setEnabled(ctx, oauthProviderID, true)
}

func (o *Operations) DisableOAuthProvider(ctx context.Context, oauthProviderID uuid.UUID) (*models.ProjectOAuthProviders, error) {
	return o.setEnabled(ctx, oauthProviderID, false)
}
