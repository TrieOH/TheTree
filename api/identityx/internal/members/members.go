// Package members owns who belongs to an organization or a project, and the
// rules for changing it. They are the same for both, and each is written here
// once:
//
//   - you change or remove only somebody below you; owners also manage each
//     other, but nobody manages the main one;
//   - nobody gives a role above their own;
//   - the main owner can't leave, only hand it over;
//   - an invitation is as good as whoever sent it.
//
// An Org or a Project only says where its members are, and how it refuses.
// The functions are generic so that each request's refusals stay its own:
// ts checks them against the spec.
package members

import (
	"context"
	"errors"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

type Service struct {
	db    *db.DB
	authz *authz.Service
	audit *audit.Log
}

func New(queries *db.DB, authz *authz.Service, log *audit.Log) *Service {
	return &Service{db: queries, authz: authz, audit: log}
}

// role is a role in either: an organization's counts the same in its projects.
type role = models.ProjectRole

// place is an organization or a project.
type place interface {
	// check refuses an actor with less than a role in it.
	check(ctx context.Context, actorID uuid.UUID, atLeast role) error
	// role is what an actor can do in it, nil for nothing.
	role(ctx context.Context, actorID uuid.UUID) (*role, error)
	// direct is the role an actor has in it by themselves, nil for none.
	direct(ctx context.Context, actorID uuid.UUID) (*role, error)
	mainOwner(ctx context.Context) (uuid.UUID, error)
	drop(ctx context.Context, actorID uuid.UUID) error
	// where is the place, for the API keys somebody made in it.
	where() (project, org *uuid.UUID)
	event(action change, actorID uuid.UUID) audit.Event

	notMember(ctx context.Context, actorID uuid.UUID) error
	cantRemoveSelf() error
	cantRemoveOwner() error
	ownerCantLeave() error
	cantLeave() error
}

// change is something that happens to a member, for the audit log.
type change int

const (
	removed change = iota
	left
	roleChanged
)

// Remove takes somebody out, by email. With revokeKeys, the API keys they made
// for the services and machines there stop too.
func Remove[P place](ctx context.Context, s *Service, caller *models.Identity, p P, email string, revokeKeys bool) error {
	// First, so nobody outside learns who has an account, or who owns it.
	err := p.check(ctx, caller.Sub.ID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	actor, err := s.db.GetActorByEmail(ctx, db.GetActorByEmailParams{Email: email})
	if errors.Is(err, database.ErrNotFound) {
		// An email without an account is one of nobody here, and answers the
		// same.
		return p.notMember(ctx, uuid.Nil())
	}
	if err != nil {
		return err
	}
	if caller.Sub.ID == actor.ID {
		return p.cantRemoveSelf()
	}
	owner, err := p.mainOwner(ctx)
	if err != nil {
		return err
	}
	if actor.ID == owner {
		return p.cantRemoveOwner()
	}
	had, err := p.direct(ctx, actor.ID)
	if err != nil {
		return err
	}
	if had == nil {
		return p.notMember(ctx, actor.ID)
	}
	err = checkManage(ctx, caller.Sub.ID, p, actor.ID)
	if err != nil {
		return err
	}
	event := p.event(removed, actor.ID)
	event.Before = audit.Fields{"role": *had}
	return s.audit.Change(ctx, s.db, &event, func(ctx context.Context) error {
		if revokeKeys {
			project, org := p.where()
			n, err := s.db.RevokeApiKeysMadeBy(ctx, db.RevokeApiKeysMadeByParams{CreatedBy: &actor.ID, ProjectID: project, OrganizationID: org})
			if err != nil {
				return err
			}
			event.After = audit.Fields{"revoked_api_keys": n}
		}
		return p.drop(ctx, actor.ID)
	})
}

// Leave takes the caller out. The API keys they made keep working, so the
// owner is told of them.
func Leave[P place](ctx context.Context, s *Service, caller *models.Identity, p P) error {
	err := p.check(ctx, caller.Sub.ID, models.ProjectRoleMember)
	if err != nil {
		return err
	}
	owner, err := p.mainOwner(ctx)
	if err != nil {
		return err
	}
	if caller.Sub.ID == owner {
		return p.ownerCantLeave()
	}
	had, err := p.direct(ctx, caller.Sub.ID)
	if err != nil {
		return err
	}
	if had == nil {
		return p.cantLeave()
	}
	event := p.event(left, caller.Sub.ID)
	event.Before = audit.Fields{"role": *had}
	return s.audit.Change(ctx, s.db, &event, func(ctx context.Context) error {
		project, org := p.where()
		err := TellOfKeysLeft(ctx, s.db, caller.Sub.ID, project, org)
		if err != nil {
			return err
		}
		return p.drop(ctx, caller.Sub.ID)
	})
}

// TellOfKeysLeft tells the owners of the projects where actorID made API keys
// for services and machines that these still work: in one project, in an
// organization's, or in every one when both are nil. It's for whoever goes
// without somebody removing them.
func TellOfKeysLeft(ctx context.Context, queries *db.DB, actorID uuid.UUID, projectID, orgID *uuid.UUID) error {
	_, err := queries.NotifyApiKeysLeft(ctx, db.NotifyApiKeysLeftParams{
		CreatedBy: actorID, ProjectID: projectID, OrganizationID: orgID,
		Kind: models.NotificationAPIKeysLeft, Category: string(models.NotificationCategoryAlert),
	})
	return err
}

// rolePlace is a place whose members, M, can get another role.
type rolePlace[M any] interface {
	place
	setRole(ctx context.Context, actorID uuid.UUID, to role) (*M, error)
	noMemberToChange() error
	cantDemoteOwner() error
}

// ChangeRole gives a member another role.
func ChangeRole[M any, P rolePlace[M]](ctx context.Context, s *Service, caller *models.Identity, p P, actorID uuid.UUID, to role) (*M, error) {
	err := p.check(ctx, caller.Sub.ID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	if caller.Sub.ID == actorID {
		return nil, errs.ErrCannotChangeOwnRole
	}
	owner, err := p.mainOwner(ctx)
	if err != nil {
		return nil, err
	}
	if actorID == owner {
		return nil, p.cantDemoteOwner()
	}
	had, err := p.direct(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if had == nil {
		return nil, p.noMemberToChange()
	}
	err = checkManage(ctx, caller.Sub.ID, p, actorID)
	if err != nil {
		return nil, err
	}
	// Nobody gives a role above their own.
	err = p.check(ctx, caller.Sub.ID, to)
	if err != nil {
		return nil, err
	}
	return s.db.InTx(ctx, func(ctx context.Context) (*M, error) {
		updated, err := p.setRole(ctx, actorID, to)
		if err != nil || to == *had {
			return updated, err
		}
		event := p.event(roleChanged, actorID)
		event.Before, event.After = audit.Fields{"role": *had}, audit.Fields{"role": to}
		return updated, s.audit.Record(ctx, event)
	})
}

// checkManage lets through whoever is above the member, and owners.
func checkManage[P place](ctx context.Context, managerID uuid.UUID, p P, actorID uuid.UUID) error {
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
func CheckMainOwner[P place](ctx context.Context, caller *models.Identity, p P) error {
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
func CheckSender[P place](ctx context.Context, s *Service, senderID uuid.UUID, p P, as models.InvitationRole) error {
	atLeast := models.ProjectRoleAdmin
	if as == models.InvitationRoleOwner {
		atLeast = models.ProjectRoleOwner
	}
	err := p.check(ctx, senderID, atLeast)
	if err != nil {
		return err
	}
	sender, err := s.db.GetActorByID(ctx, senderID)
	if err != nil {
		return err
	}
	if sender.DeactivatedAt != nil {
		return libauthz.ErrInsufficientRole
	}
	return nil
}
