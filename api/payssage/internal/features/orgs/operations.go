package orgs

import (
	"context"
	"errors"
	"payssage/errs"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	Orgs        ports.OrganizationRepo
	Invitations ports.InvitationRepo
	Jobs        libjobs.Enqueuer
	IDX         *idx.Client
	Authz       *authz.Service
	Tx          database.TxRunner
	Audit       *audit.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) CreateOrganization(ctx context.Context, in models.CreateOrganizationInput) (*models.Organization, error) {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return nil, err
	}

	org := models.Organization{
		OwnerID: ident.Sub.ID,
		Name:    in.Name,
		Slug:    in.Slug,
	}

	event := audit.Event{Action: models.AuditOrganizationCreated, After: audit.Fields{"name": in.Name}}
	var created *models.Organization
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = o.Orgs.Create(ctx, org)
		if err != nil {
			return err
		}
		event.Target, event.OrganizationID = &created.ID, &created.ID

		owner := models.OrganizationMember{
			MemberID:       ident.Sub.ID,
			OrganizationID: created.ID,
			Role:           models.OrganizationRoleOwner,
		}

		err := o.Orgs.AddMember(ctx, owner)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return nil, err
	}

	return created, err
}

func (o *Operations) GetOrganizationMemberByEmail(ctx context.Context, memberEmail string, organizationID uuid.UUID) (*models.OrganizationMember, error) {
	_, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	actor, err := o.IDX.Actors.GetByEmail(ctx, memberEmail)
	if err != nil {
		return nil, err
	}

	member, err := o.Orgs.GetMember(ctx, actor.ID, organizationID)
	if err != nil {
		return nil, err
	}

	return member, nil
}

func (o *Operations) GetOrganizationMemberByID(ctx context.Context, memberID, organizationID uuid.UUID) (*models.OrganizationMember, error) {
	_, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	actor, err := o.IDX.Actors.GetByID(ctx, memberID)
	if err != nil {
		return nil, err
	}

	member, err := o.Orgs.GetMember(ctx, actor.ID, organizationID)
	if err != nil {
		return nil, err
	}

	return member, nil
}

func (o *Operations) ListOrganizationMembers(ctx context.Context, organizationID uuid.UUID) (members []models.OrganizationMember, err error) {
	_, err = o.Authz.Org(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	members, err = o.Orgs.ListMembers(ctx, organizationID)
	if err != nil {
		return nil, err
	}

	return members, nil
}

// ListOrganizations lists the caller's organizations, or only their own
// deleted ones, which they can still restore.
func (o *Operations) ListOrganizations(ctx context.Context, deleted *bool) ([]models.Organization, error) {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return nil, err
	}

	onlyDeleted := deleted != nil && *deleted
	ownOrgs, err := o.Orgs.ListOwned(ctx, ident.Sub.ID, onlyDeleted)
	if err != nil || onlyDeleted {
		return ownOrgs, err
	}

	joinedOrgs, err := o.Orgs.ListJoined(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}

	return append(ownOrgs, joinedOrgs...), nil
}

func (o *Operations) RemoveOrganizationMember(ctx context.Context, payload models.RemoveOrganizationMemberInput) error {
	_, err := o.Authz.Org(ctx, payload.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}
	actor, err := o.IDX.Actors.GetByEmail(ctx, payload.ActorEmail)
	if err != nil {
		return err
	}
	_, err = o.otherMember(ctx, payload.OrganizationID, actor.ID)
	if err != nil {
		return err
	}
	return o.removeMember(ctx, payload.OrganizationID, actor.ID)
}

// otherMember is a member the caller, an admin, may remove or change. Another
// admin is up to the owner.
func (o *Operations) otherMember(ctx context.Context, organizationID, memberID uuid.UUID) (*models.OrganizationMember, error) {
	ident, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	if ident.Sub.ID == memberID {
		return nil, errs.ErrRemoveSelfFromOrg
	}
	member, err := o.Orgs.GetMember(ctx, memberID, organizationID)
	if errors.Is(err, database.ErrNotFound) {
		return nil, errs.ErrNotOrgMember
	}
	if err != nil {
		return nil, err
	}
	switch member.Role {
	case models.OrganizationRoleOwner:
		return nil, errs.ErrRemoveOrgOwner
	case models.OrganizationRoleAdmin:
		_, err = o.Authz.Org(ctx, organizationID, models.OrganizationRoleOwner)
	case models.OrganizationRoleFinance, models.OrganizationRoleMember:
	}
	return member, err
}

// removeMember also takes back the invitations they sent.
func (o *Operations) removeMember(ctx context.Context, organizationID, memberID uuid.UUID) error {
	event := audit.Event{Action: models.AuditMemberRemoved, OrganizationID: &organizationID, Target: &memberID}
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Invitations.RevokeBy(ctx, organizationID, memberID)
		if err != nil {
			return err
		}
		err = o.Orgs.RemoveMember(ctx, memberID, organizationID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	return err
}

func (o *Operations) SetOrganizationMemberRole(ctx context.Context, organizationID, memberID uuid.UUID, role models.OrganizationRole) (*models.OrganizationMember, error) {
	before, err := o.otherMember(ctx, organizationID, memberID)
	if err != nil {
		return nil, err
	}
	event := audit.Event{
		Action: models.AuditMemberRole, OrganizationID: &organizationID, Target: &memberID,
		Before: audit.Fields{"role": before.Role}, After: audit.Fields{"role": role},
	}
	var member *models.OrganizationMember
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if role != models.OrganizationRoleAdmin {
			err := o.Invitations.RevokeBy(ctx, organizationID, memberID)
			if err != nil {
				return err
			}
		}
		member, err = o.Orgs.SetRole(ctx, memberID, organizationID, role)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	return member, err
}

func (o *Operations) LeaveOrganization(ctx context.Context, organizationID uuid.UUID) error {
	ident, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return err
	}
	org, err := o.Orgs.GetByID(ctx, organizationID)
	if err != nil {
		return err
	}
	if org.OwnerID == ident.Sub.ID {
		return errs.ErrOwnerCantLeave
	}
	return o.removeMember(ctx, organizationID, ident.Sub.ID)
}
