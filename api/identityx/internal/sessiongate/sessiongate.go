// Package sessiongate decides whether a project's people may sign in to it.
// Every way to start or renew a session crosses it (a password login, a
// social login, a refresh, a first password), and so does a sign-up. Today a
// project closes when its owner is late with the project agreement
// (ADR-0032).
//
// A closed project must not trap anybody's data. Whoever proves an account
// gets a data access token with the refusal: it isn't a session, no other
// app takes it, and IdentityX only takes it for the data export and for
// deactivating the account.
package sessiongate

import (
	"context"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/tokens"
	"IdentityX/models"
)

// ProjectChecker says whether a project is closed to sign-ins.
type ProjectChecker interface {
	ProjectClosed(ctx context.Context, projectID uuid.UUID) (bool, error)
}

type Gate struct {
	projects ProjectChecker
	tokens   *tokens.ActionTokenManager
}

func New(projects ProjectChecker, actionTokens *tokens.ActionTokenManager) *Gate {
	return &Gate{projects: projects, tokens: actionTokens}
}

// CheckSignUp refuses a new account in a closed project. A nil project is
// the platform, which never closes. A nil gate, in unit tests, lets
// everybody through.
func (g *Gate) CheckSignUp(ctx context.Context, projectID *uuid.UUID) error {
	if g == nil || projectID == nil {
		return nil
	}
	closed, err := g.projects.ProjectClosed(ctx, *projectID)
	if err != nil || !closed {
		return err
	}
	return &errs.ProjectAgreementOverdueError{}
}

// CheckSession refuses a session to an account of a closed project. Call it
// only once the caller proved the account is theirs: the refusal carries a
// data access token for it.
func (g *Gate) CheckSession(ctx context.Context, actor *models.Actor) error {
	if g == nil || actor.ProjectID == nil || actor.Type != models.HumanActorType {
		return nil
	}
	closed, err := g.projects.ProjectClosed(ctx, *actor.ProjectID)
	if err != nil || !closed {
		return err
	}
	token, ttl, err := g.tokens.MintDataAccess(actor)
	if err != nil {
		return err
	}
	return &errs.ProjectAgreementOverdueError{DataAccessToken: token, DataAccessExpiresIn: int(ttl.Seconds())}
}
