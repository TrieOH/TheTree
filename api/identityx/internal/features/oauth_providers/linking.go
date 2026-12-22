package oauth_providers

import (
	"context"
	"errors"
	"time"

	"IdentityX/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
)

// Explicit linking (ADR-0027): a signed-in human adds or removes OAuth
// providers on its own account. The flow reuses the sign-in's one-time
// state, with the state bound to the actor who started it: the link
// callback only accepts a state its own caller created, so a forged
// redirect (someone else's code and state) can never attach a provider
// account to the wrong account, and the sign-in callback refuses link
// states altogether.

// requireHumanCaller loads the authenticated actor and refuses anything but
// a human, checking both the token claim and the stored actor type.
func (o *Operations) requireHumanCaller(ctx context.Context) (*models.Actor, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if ident.Sub.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}
	actor, err := o.Actors.GetByID(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	if actor.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}
	return actor, nil
}

// ListLinkedIdentities lists the providers linked to the caller's account,
// oldest first, without any provider token.
func (o *Operations) ListLinkedIdentities(ctx context.Context) ([]models.LinkedIdentity, error) {
	actor, err := o.requireHumanCaller(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := o.External.ListByActor(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	out := make([]models.LinkedIdentity, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.LinkedIdentity{Provider: r.Provider, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

// GetIdentityLinkConnect starts a link flow in the caller's own scope and
// returns the provider's consent URL. The state remembers the caller.
func (o *Operations) GetIdentityLinkConnect(ctx context.Context, provider string) (string, error) {
	actor, err := o.requireHumanCaller(ctx)
	if err != nil {
		return "", err
	}
	p, ok := o.Meta[provider]
	if !ok {
		return "", &errs.UnsupportedProviderError{Provider: provider}
	}
	resolved, err := o.resolveLoginProvider(ctx, provider, actor.ProjectID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return "", &errs.ProviderNotConfiguredError{Provider: provider, ForProject: true}
		}
		return "", err
	}
	// Linking adds a new identity, which a disabled provider never does.
	if resolved.Disabled {
		return "", &errs.ProviderDisabledError{Provider: provider}
	}
	state, err := o.createLoginState(ctx, provider, actor.ProjectID, &actor.ID)
	if err != nil {
		return "", err
	}
	return p.Config(resolved.Creds).AuthCodeURL(state), nil
}

// PostIdentityLinkCallback finishes a link flow: the state must be a link
// state the caller started, then the provider account is attached to the
// caller. A provider account another account in the scope already holds
// is refused; the caller's own is a no-op that refreshes its tokens.
func (o *Operations) PostIdentityLinkCallback(ctx context.Context, provider, code, state string) (*models.LinkedIdentity, error) {
	actor, err := o.requireHumanCaller(ctx)
	if err != nil {
		return nil, err
	}
	loginState, err := o.consumeState(ctx, state)
	if err != nil {
		return nil, err
	}
	if string(loginState.Provider) != provider || loginState.LinkActorID == nil || *loginState.LinkActorID != actor.ID {
		return nil, errs.ErrOAuthStateMismatch
	}
	if time.Now().After(loginState.ExpiresAt) {
		return nil, errs.ErrOAuthStateExpired
	}

	resolved, err := o.resolveLoginProvider(ctx, provider, actor.ProjectID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, &errs.ProviderRemovedError{Provider: provider}
		}
		return nil, err
	}
	if resolved.Disabled {
		return nil, &errs.ProviderDisabledError{Provider: provider}
	}

	account, err := o.fetchProviderAccount(ctx, provider, resolved.Creds, code)
	if err != nil {
		return nil, err
	}

	existing, err := o.External.GetByProviderAndSubject(ctx, provider, account.info.SubString(), actor.ProjectID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, err
	}
	if existing != nil {
		if existing.ActorID != actor.ID {
			return nil, errs.ErrIdentityLinkedToAnotherAccount
		}
		_, err = o.External.UpdateTokens(ctx, account.identityRow(actor.ID), actor.ProjectID)
		if err != nil {
			return nil, err
		}
		return &models.LinkedIdentity{Provider: existing.Provider, CreatedAt: existing.CreatedAt}, nil
	}

	err = o.Gate.CheckIdentity(ctx, actor.ProjectID, provider, account.info.SubString(), nil)
	if err != nil {
		return nil, err
	}
	created, err := o.External.Create(ctx, account.identityRow(actor.ID))
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, identityEvent(models.AuditUserIdentityLinked, actor, provider))
	return &models.LinkedIdentity{Provider: created.Provider, CreatedAt: created.CreatedAt}, nil
}

// UnlinkIdentity removes the caller's identity for the provider, unless it
// is the account's last way to sign in (no password, no other provider).
// The actor row is locked while checking, so two unlinks (or an unlink and
// a concurrent change) cannot both pass the check and strand the account.
func (o *Operations) UnlinkIdentity(ctx context.Context, provider string) error {
	caller, err := o.requireHumanCaller(ctx)
	if err != nil {
		return err
	}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		actor, err := o.Actors.GetByIDForUpdate(ctx, caller.ID)
		if err != nil {
			return err
		}
		rows, err := o.External.ListByActor(ctx, actor.ID)
		if err != nil {
			return err
		}
		linked, others := false, 0
		for _, r := range rows {
			if string(r.Provider) == provider {
				linked = true
			} else {
				others++
			}
		}
		if !linked {
			return errs.ErrExternalIdentityNotFound
		}
		if actor.PasswordHash == nil && others == 0 {
			return errs.ErrLastSignInMethod
		}
		deleted, err := o.External.DeleteByActorAndProvider(ctx, actor.ID, models.OAuthProvider(provider))
		if err != nil {
			return err
		}
		if !deleted {
			return errs.ErrExternalIdentityNotFound
		}
		return nil
	})
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, identityEvent(models.AuditUserIdentityUnlinked, caller, provider))
	return nil
}

// consumeState reads a one-time state and deletes it whatever happens next,
// so it can never be replayed.
func (o *Operations) consumeState(ctx context.Context, state string) (*models.OAuthLoginState, error) {
	loginState, err := o.LoginStates.GetByState(ctx, state)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errs.ErrOAuthStateNotFound
		}
		return nil, err
	}
	err = o.LoginStates.DeleteState(ctx, loginState.ID)
	if err != nil {
		return nil, err
	}
	return loginState, nil
}
