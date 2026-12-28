// Package members says who may change who belongs to an organization or a
// project. The rules are the same for both, and each is written here once:
//
//   - you change or remove only somebody below you; owners also manage each
//     other, but nobody manages the main one;
//   - nobody gives a role above their own;
//   - the main owner can't leave, only hand it over;
//   - an invitation is as good as whoever sent it.
//
// An Org or a Project only says where its members are, and how it refuses. The
// functions are generic so that each request's refusals stay its own: ts checks
// them against the spec. features/members makes the changes.
package members

import (
	"context"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/rules/authz"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

type Rules struct {
	db    *db.DB
	authz *authz.Service
}

func New(queries *db.DB, authz *authz.Service) *Rules { return &Rules{db: queries, authz: authz} }

// role is a role in either: an organization's counts the same in its projects.
type role = models.ProjectRole

// Place is an organization or a project.
type Place interface {
	// check refuses an actor with less than a role in it.
	check(ctx context.Context, actorID uuid.UUID, atLeast role) error
	// role is what an actor can do in it, nil for nothing.
	role(ctx context.Context, actorID uuid.UUID) (*role, error)
	// direct is the role an actor has in it by themselves, nil for none.
	direct(ctx context.Context, actorID uuid.UUID) (*role, error)
	mainOwner(ctx context.Context) (uuid.UUID, error)

	notMember(ctx context.Context, actorID uuid.UUID) error
	cantRemoveSelf() error
	cantRemoveOwner() error
	ownerCantLeave() error
	cantLeave() error
}

// CheckAdmin refuses whoever isn't an admin of the place. Ask it before saying
// anything about who else has an account, or who owns it.
func CheckAdmin[P Place](ctx context.Context, caller *models.Identity, p P) error {
	return p.check(ctx, caller.Sub.ID, models.ProjectRoleAdmin)
}

// NotMember is how the place refuses to remove somebody who isn't in it. A nil
// ID is an email without an account, which answers the same.
func NotMember[P Place](ctx context.Context, p P, actorID uuid.UUID) error {
	return p.notMember(ctx, actorID)
}

// CheckRemove says whether the caller, an admin, may remove a member, and gives
// the role they have.
func CheckRemove[P Place](ctx context.Context, caller *models.Identity, p P, actorID uuid.UUID) (role, error) {
	if caller.Sub.ID == actorID {
		return "", p.cantRemoveSelf()
	}
	owner, err := p.mainOwner(ctx)
	if err != nil {
		return "", err
	}
	if actorID == owner {
		return "", p.cantRemoveOwner()
	}
	had, err := p.direct(ctx, actorID)
	if err != nil {
		return "", err
	}
	if had == nil {
		return "", p.notMember(ctx, actorID)
	}
	return *had, checkManage(ctx, caller.Sub.ID, p, actorID)
}

// CheckLeave says whether the caller may leave, and gives the role they have.
func CheckLeave[P Place](ctx context.Context, caller *models.Identity, p P) (role, error) {
	err := p.check(ctx, caller.Sub.ID, models.ProjectRoleMember)
	if err != nil {
		return "", err
	}
	owner, err := p.mainOwner(ctx)
	if err != nil {
		return "", err
	}
	if caller.Sub.ID == owner {
		return "", p.ownerCantLeave()
	}
	had, err := p.direct(ctx, caller.Sub.ID)
	if err != nil {
		return "", err
	}
	if had == nil {
		return "", p.cantLeave()
	}
	return *had, nil
}

// RolePlace is a place whose members can get another role.
type RolePlace interface {
	Place
	noMemberToChange() error
	cantDemoteOwner() error
}

// CheckChangeRole says whether the caller may give a member the role to, and
// gives the one they have.
func CheckChangeRole[P RolePlace](ctx context.Context, caller *models.Identity, p P, actorID uuid.UUID, to role) (role, error) {
	err := p.check(ctx, caller.Sub.ID, models.ProjectRoleAdmin)
	if err != nil {
		return "", err
	}
	if caller.Sub.ID == actorID {
		return "", errs.ErrCannotChangeOwnRole
	}
	owner, err := p.mainOwner(ctx)
	if err != nil {
		return "", err
	}
	if actorID == owner {
		return "", p.cantDemoteOwner()
	}
	had, err := p.direct(ctx, actorID)
	if err != nil {
		return "", err
	}
	if had == nil {
		return "", p.noMemberToChange()
	}
	err = checkManage(ctx, caller.Sub.ID, p, actorID)
	if err != nil {
		return "", err
	}
	// Nobody gives a role above their own.
	return *had, p.check(ctx, caller.Sub.ID, to)
}

// checkManage lets through whoever is above the member, and owners.
func checkManage[P Place](ctx context.Context, managerID uuid.UUID, p P, actorID uuid.UUID) error {
	mine, err := p.role(ctx, managerID)
	if err != nil {
		return err
	}
	theirs, err := p.role(ctx, actorID)
	if err != nil {
		return err
	}
	if mine == nil || theirs == nil { // gone since they were checked
		return libauthz.ErrInsufficientRole
	}
	if theirs.Rank() < mine.Rank() || *mine == models.ProjectRoleOwner {
		return nil
	}
	return libauthz.ErrInsufficientRole
}

// CheckMainOwner lets through only the main owner: members can have the owner
// role too, but they can't hand it over or delete it.
func CheckMainOwner[P Place](ctx context.Context, caller *models.Identity, p P) error {
	// First, so nobody outside learns that it exists.
	err := p.check(ctx, caller.Sub.ID, models.ProjectRoleOwner)
	if err != nil {
		return err
	}
	owner, err := p.mainOwner(ctx)
	if err != nil {
		return err
	}
	if caller.Sub.ID != owner {
		return libauthz.ErrInsufficientRole
	}
	return nil
}

// CheckSender is who may invite somebody as a role: an admin, and an owner to
// make another one. Sending an invitation asks it, and so does accepting one:
// it is only as good as whoever sent it.
func CheckSender[P Place](ctx context.Context, r *Rules, senderID uuid.UUID, p P, as models.InvitationRole) error {
	atLeast := models.ProjectRoleAdmin
	if as == models.InvitationRoleOwner {
		atLeast = models.ProjectRoleOwner
	}
	err := p.check(ctx, senderID, atLeast)
	if err != nil {
		return err
	}
	sender, err := r.db.GetActorByID(ctx, senderID)
	if err != nil {
		return err
	}
	if sender.DeactivatedAt != nil {
		return libauthz.ErrInsufficientRole
	}
	return nil
}
