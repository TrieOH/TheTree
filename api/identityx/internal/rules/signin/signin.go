// Package signin says who may start a session, and who may sign up. Every way
// to start or renew a session asks it (a password login, a social login, a
// refresh, a first password), and so does a sign-up. A banned person is
// refused, and so is everybody in a project that is closed: banned, by itself
// or with its owner (ADR-0033), or whose owner is late with the project
// agreement (ADR-0032).
//
// It only answers. What a refused person still gets, a token to take their data
// with them, is given by features/sessions.
package signin

import (
	"context"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/models"
	"lib/crypto"
)

// ProjectChecker says whether a project is closed to sign-ins because its
// owner is late with the agreement.
type ProjectChecker interface {
	ProjectClosed(ctx context.Context, projectID uuid.UUID) (bool, error)
}

type Deps struct {
	Projects ProjectChecker
	DB       *db.DB
	Hasher   *crypto.Hasher
	// ContactEmail is where a banned person writes when their project has no
	// address of its own.
	ContactEmail string
}

// Rules lets everybody through when it's nil, in unit tests.
type Rules struct{ Deps }

func New(d Deps) *Rules { return &Rules{Deps: d} }

// CheckSignUp refuses a new account in a closed project. A nil project is
// the platform, which never closes. Who signs up is CheckEmail's and
// CheckIdentity's to check.
func (r *Rules) CheckSignUp(ctx context.Context, projectID *uuid.UUID) error {
	if r == nil || projectID == nil {
		return nil
	}
	blocked, err := r.DB.IsProjectBlocked(ctx, projectID)
	if err != nil {
		return err
	}
	if blocked {
		return &errs.ProjectBannedError{}
	}
	closed, err := r.Projects.ProjectClosed(ctx, *projectID)
	if err != nil || !closed {
		return err
	}
	return &errs.ProjectAgreementOverdueError{}
}

// CheckEmail refuses a new account, or a new address for one, with the email
// of somebody banned from the scope. Nobody proved the email yet, so the
// answer is the one a taken email gets, and tells a stranger nothing else.
func (r *Rules) CheckEmail(ctx context.Context, projectID *uuid.UUID, email string) error {
	if r == nil {
		return nil
	}
	ban, err := r.DB.FindIdentityBan(ctx, db.FindIdentityBanParams{ProjectID: projectID, Hashes: []string{r.Hasher.Email(email)}})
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
func (r *Rules) CheckIdentity(ctx context.Context, projectID *uuid.UUID, provider, subject string, provenEmail *string) error {
	if r == nil {
		return nil
	}
	hashes := []string{r.Hasher.Identity(provider, subject)}
	if provenEmail != nil {
		hashes = append(hashes, r.Hasher.Email(*provenEmail))
	}
	ban, err := r.DB.FindIdentityBan(ctx, db.FindIdentityBanParams{ProjectID: projectID, Hashes: hashes})
	if err != nil || ban == nil {
		return err
	}
	return r.banned(ban)
}

// CheckSession refuses a session to a banned account, and to any account of
// a closed project. Call it only once the caller proved the account is
// theirs: the refusal says why they were banned.
func (r *Rules) CheckSession(ctx context.Context, actor *models.Actor) error {
	if r == nil || actor.Type != models.HumanActorType {
		return nil
	}
	block, err := r.DB.GetSessionBlock(ctx, actor.ID)
	switch {
	case err != nil:
		return err
	case block.BanReason != nil:
		return r.banned(&models.PersonBan{Reason: *block.BanReason, SupportEmail: block.SupportEmail})
	case actor.ProjectID == nil:
		return nil
	case block.ProjectBlocked:
		return &errs.ProjectBannedError{}
	}
	closed, err := r.Projects.ProjectClosed(ctx, *actor.ProjectID)
	if err != nil || !closed {
		return err
	}
	return &errs.ProjectAgreementOverdueError{}
}

func (r *Rules) banned(ban *models.PersonBan) error {
	contact := r.ContactEmail
	if ban.SupportEmail != nil {
		contact = *ban.SupportEmail
	}
	return &errs.AccountBannedError{Reason: ban.Reason, ContactEmail: contact}
}

// Human is the caller's account, refusing anything but a human: it checks
// both the token's claim and the stored actor type.
func Human(ctx context.Context, queries *db.DB, caller *models.Identity) (*models.Actor, error) {
	if caller.Sub.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}
	actor, err := queries.GetActorByID(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}
	if actor.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}
	return actor, nil
}

// Gone reports whether a deactivated account is past the window to come back
// in. Signing in to it is then refused like a wrong password.
func Gone(actor *models.Actor) bool {
	return actor.DeactivatedAt != nil && time.Since(*actor.DeactivatedAt) >= models.AccountDeactivationGraceWindow
}
