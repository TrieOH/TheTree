package sessions

import (
	"context"
	"errors"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/rules/signin"
	"IdentityX/models"
)

// LegalAccess says whether somebody is held back by a legal document they
// haven't accepted (legal_documents.Operations, which needs this package).
type LegalAccess interface {
	CheckAccess(ctx context.Context, actorID uuid.UUID) error
}

type Deps struct {
	DB     *db.DB
	Tokens *Manager
	Legal  LegalAccess
	Audit  *audit_log.Log
	Now    func() time.Time // time.Now when nil
}

// Operations is a session once it's there: saying whose it is, renewing it and
// ending it. features/authn and features/oauth_providers start one.
type Operations struct{ Deps }

func New(d Deps) *Operations {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Operations{Deps: d}
}

// GetIntrospect answers who the caller is: the identity the request
// authenticated as, whether it has a password, and whether a legal document
// holds it back. Both come from the credential for free; only a token minted
// while the account had no password, or whose legal deadline passed, reads
// the account again, so what was done since (on another device) shows.
func (o *Operations) GetIntrospect(ctx context.Context, caller *models.Identity) (*models.Identity, error) {
	out := *caller
	if out.NeedsPasswordSetup() {
		actor, err := o.DB.GetActorByID(ctx, out.Sub.ID)
		if err != nil {
			return nil, err
		}
		out.HasPassword = actor.PasswordHash != nil
		out.PasswordSetupRequired = !out.HasPassword
	}
	if out.LegalAcceptanceOverdue(o.Now()) {
		err := o.Legal.CheckAccess(ctx, out.Sub.ID)
		_, overdue := errors.AsType[*errs.LegalAcceptanceOverdueError](err)
		if err != nil && !overdue {
			return nil, err
		}
		out.LegalAcceptanceRequired = overdue
	}
	return &out, nil
}

// PostLogout ends the session of the access token the request
// authenticated with: the tokens module blacklists it, and the refresh token
// minted with it stops working too.
func (o *Operations) PostLogout(ctx context.Context, caller *models.Identity) error {
	accessToken, err := models.RequireAccessToken(ctx)
	if err != nil {
		return err
	}
	err = o.Tokens.Revoke(ctx, accessToken)
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, audit_log.Event{Action: models.AuditUserLogout, Target: &caller.Sub.ID, ProjectID: caller.Sub.ProjectID})
	return nil
}

// PostLogoutAll revokes every active session (access and refresh tokens)
// belonging to the authenticated human actor across all devices. Works for
// both platform and project-scoped actors; service/machine actors are refused.
func (o *Operations) PostLogoutAll(ctx context.Context, caller *models.Identity) error {
	actor, err := signin.Human(ctx, o.DB, caller)
	if err != nil {
		return err
	}
	err = o.Tokens.EndSessions(ctx, actor, "logout_all")
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, audit_log.ByUser(models.AuditUserLogoutAll, actor))
	return nil
}

// PostRefresh rotates the session: the tokens module verifies the old refresh
// token, blacklists it and the access token it anchors, and mints a fresh
// pair for the actor. Fail-closed — if the old pair cannot be revoked, no
// new pair is issued.
func (o *Operations) PostRefresh(ctx context.Context, refreshToken string) (*models.UserTokensOutput, error) {
	actor, tokens, err := o.Tokens.Rotate(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, audit_log.ByUser(models.AuditUserTokenRefreshed, actor))
	return tokens, nil
}
