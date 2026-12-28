package sessions

import (
	"context"
	"errors"

	"IdentityX/gen/errs"
	"IdentityX/internal/rules/signin"
	"IdentityX/models"
)

// Gate asks rules/signin about somebody who proved an account is theirs, and
// doesn't trap their data when the answer is no: a closed project's refusal
// carries a data access token. It isn't a session, no other app takes it, and
// IdentityX only takes it for the data export and for deactivating the account.
//
// Gate lets everybody through when it's nil, in unit tests.
type Gate struct {
	rules  *signin.Rules
	tokens *ActionTokenManager
}

func NewGate(rules *signin.Rules, tokens *ActionTokenManager) *Gate {
	return &Gate{rules: rules, tokens: tokens}
}

// CheckSignIn is CheckSession for somebody signing in, who may come back to an
// account they closed. Past the days they have for that, it's refused like a
// wrong password, and before anything else is said about it.
func (g *Gate) CheckSignIn(ctx context.Context, actor *models.Actor) error {
	if signin.Gone(actor) {
		return errs.ErrInvalidCredentials
	}
	return g.CheckSession(ctx, actor)
}

// CheckSession refuses a session to a banned account, and to any account of a
// closed project.
func (g *Gate) CheckSession(ctx context.Context, actor *models.Actor) error {
	if g == nil {
		return nil
	}
	err := g.rules.CheckSession(ctx, actor)
	var banned *errs.ProjectBannedError
	var overdue *errs.ProjectAgreementOverdueError
	switch {
	case errors.As(err, &banned):
		banned.DataAccessToken, banned.DataAccessExpiresIn, err = g.dataAccess(actor)
		if err != nil {
			return err
		}
		return banned
	case errors.As(err, &overdue):
		overdue.DataAccessToken, overdue.DataAccessExpiresIn, err = g.dataAccess(actor)
		if err != nil {
			return err
		}
		return overdue
	}
	return err
}

func (g *Gate) dataAccess(actor *models.Actor) (token string, seconds int, err error) {
	token, ttl, err := g.tokens.MintDataAccess(actor)
	return token, int(ttl.Seconds()), err
}
