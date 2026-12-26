// Package sessiongate decides who may start a session, and who may sign up.
// Every way to start or renew a session crosses it (a password login, a
// social login, a refresh, a first password), and so does a sign-up. A
// banned person is refused, and so is everybody in a project that is closed:
// banned, by itself or with its owner (ADR-0033), or whose owner is late with
// the project agreement (ADR-0032). A project that isn't verified only takes
// so many people (ADR-0034).
//
// A closed project must not trap anybody's data. Whoever proves an account
// gets a data access token with the refusal: it isn't a session, no other
// app takes it, and IdentityX only takes it for the data export and for
// deactivating the account. A banned person gets an address to write to
// instead.
package sessiongate

import (
	"context"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/accounts"
	"IdentityX/internal/keyedhash"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/tokens"
	"IdentityX/models"
)

// ProjectChecker says whether a project is closed to sign-ins because its
// owner is late with the agreement.
type ProjectChecker interface {
	ProjectClosed(ctx context.Context, projectID uuid.UUID) (bool, error)
}

// SignUpLimit holds back a project that isn't verified (ADR-0034).
type SignUpLimit interface {
	TakePlace(ctx context.Context, projectID uuid.UUID) (warn bool, err error)
	Refresh(ctx context.Context, projectIDs ...uuid.UUID)
}

type Deps struct {
	Projects ProjectChecker
	Limit    SignUpLimit
	DB       *sqlc.DB
	Hasher   *keyedhash.Hasher
	Tokens   *tokens.ActionTokenManager
	// ContactEmail is where a banned person writes when their project has no
	// address of its own.
	ContactEmail string
}

// Gate lets everybody through when it's nil, in unit tests.
type Gate struct{ Deps }

func New(d Deps) *Gate { return &Gate{Deps: d} }

// CheckSignUp refuses a new account in a closed project. A nil project is
// the platform, which never closes. Who signs up is CheckEmail's and
// CheckIdentity's to check.
func (g *Gate) CheckSignUp(ctx context.Context, projectID *uuid.UUID) error {
	if g == nil || projectID == nil {
		return nil
	}
	blocked, err := g.DB.IsProjectBlocked(ctx, projectID)
	if err != nil {
		return err
	}
	if blocked {
		return &errs.ProjectBannedError{}
	}
	closed, err := g.Projects.ProjectClosed(ctx, *projectID)
	if err != nil || !closed {
		return err
	}
	return &errs.ProjectAgreementOverdueError{}
}

// Place is one more person in a project, once TakePlace gave it.
type Place struct {
	limit     SignUpLimit
	projectID uuid.UUID
	warn      bool
}

// Taken is called once the account committed. It warns the project's owner
// when there are few places left.
func (p Place) Taken(ctx context.Context) {
	if p.warn {
		p.limit.Refresh(ctx, p.projectID)
	}
}

// TakePlace refuses one more person in a project that isn't verified and is
// full. Every way to create a person's account calls it, in the transaction
// that creates it and before anything there that tells whether the email is
// free: a full project answers everybody the same. A nil project is the
// platform, which has no limit.
func (g *Gate) TakePlace(ctx context.Context, projectID *uuid.UUID) (Place, error) {
	if g == nil || projectID == nil {
		return Place{}, nil
	}
	warn, err := g.Limit.TakePlace(ctx, *projectID)
	return Place{limit: g.Limit, projectID: *projectID, warn: warn}, err
}

// CheckEmail refuses a new account, or a new address for one, with the email
// of somebody banned from the scope. Nobody proved the email yet, so the
// answer is the one a taken email gets, and tells a stranger nothing else.
func (g *Gate) CheckEmail(ctx context.Context, projectID *uuid.UUID, email string) error {
	if g == nil {
		return nil
	}
	ban, err := g.DB.FindIdentityBan(ctx, sqlc.FindIdentityBanParams{ProjectID: projectID, Hashes: []string{g.Hasher.Email(email)}})
	if err != nil {
		return err
	}
	if ban != nil {
		return errs.ErrEmailTakenForScope
	}
	return nil
}

// CheckIdentity refuses an account at a sign-in provider that belongs to
// somebody banned from the scope. The provider proved it's the caller's.
// provenEmail is its email when the provider vouches for that too and it's
// for a new account, nil otherwise.
func (g *Gate) CheckIdentity(ctx context.Context, projectID *uuid.UUID, provider, subject string, provenEmail *string) error {
	if g == nil {
		return nil
	}
	hashes := []string{g.Hasher.Identity(provider, subject)}
	if provenEmail != nil {
		hashes = append(hashes, g.Hasher.Email(*provenEmail))
	}
	ban, err := g.DB.FindIdentityBan(ctx, sqlc.FindIdentityBanParams{ProjectID: projectID, Hashes: hashes})
	if err != nil || ban == nil {
		return err
	}
	return g.banned(ban)
}

// CheckSignIn is CheckSession for somebody signing in, who may come back to an
// account they closed. Past the days they have for that, it's refused like a
// wrong password, and before anything else is said about it.
func (g *Gate) CheckSignIn(ctx context.Context, actor *models.Actor) error {
	if accounts.Gone(actor) {
		return errs.ErrInvalidCredentials
	}
	return g.CheckSession(ctx, actor)
}

// CheckSession refuses a session to a banned account, and to any account of
// a closed project. Call it only once the caller proved the account is
// theirs: the refusal says why they were banned, or carries a data access
// token for the account.
func (g *Gate) CheckSession(ctx context.Context, actor *models.Actor) error {
	if g == nil || actor.Type != models.HumanActorType {
		return nil
	}
	block, err := g.DB.GetSessionBlock(ctx, actor.ID)
	switch {
	case err != nil:
		return err
	case block.BanReason != nil:
		return g.banned(&models.PersonBan{Reason: *block.BanReason, SupportEmail: block.SupportEmail})
	case actor.ProjectID == nil:
		return nil
	case block.ProjectBlocked:
		token, seconds, err := g.dataAccess(actor)
		if err != nil {
			return err
		}
		return &errs.ProjectBannedError{DataAccessToken: token, DataAccessExpiresIn: seconds}
	}
	closed, err := g.Projects.ProjectClosed(ctx, *actor.ProjectID)
	if err != nil || !closed {
		return err
	}
	token, seconds, err := g.dataAccess(actor)
	if err != nil {
		return err
	}
	return &errs.ProjectAgreementOverdueError{DataAccessToken: token, DataAccessExpiresIn: seconds}
}

func (g *Gate) dataAccess(actor *models.Actor) (token string, seconds int, err error) {
	token, ttl, err := g.Tokens.MintDataAccess(actor)
	return token, int(ttl.Seconds()), err
}

func (g *Gate) banned(ban *models.PersonBan) error {
	contact := g.ContactEmail
	if ban.SupportEmail != nil {
		contact = *ban.SupportEmail
	}
	return &errs.AccountBannedError{Reason: ban.Reason, ContactEmail: contact}
}
