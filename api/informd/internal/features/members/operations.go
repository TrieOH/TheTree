// Package members is the people of organizations, namespaces, groups and
// forms: who is there, and with what role. The four work the same.
package members

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListMyMemberships(ctx context.Context, caller *idx.Identity) ([]models.Membership, error) {
	return o.DB.ListMyMemberships(ctx, caller.Sub.ID)
}

func (o *Operations) list(ctx context.Context, at models.Place) ([]models.Member, error) {
	_, err := o.Authz.At(ctx, at, models.RoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.ListMembersAt(ctx, db.ListMembersAtParams{
		OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID,
	})
}

// changeable is a member the caller, an admin, may change or remove. Another
// admin is up to the owner of the place, or of what it is in.
func (o *Operations) changeable(ctx context.Context, at models.Place, userID uuid.UUID) (*models.Member, error) {
	_, err := o.Authz.At(ctx, at, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	member, err := o.member(ctx, at, userID)
	if err != nil {
		return nil, err
	}
	switch member.Role {
	case models.RoleOwner:
		return nil, errs.ErrOwnerStays
	case models.RoleAdmin:
		_, err = o.Authz.At(ctx, at, models.RoleOwner)
	case models.RoleMember:
	}
	return member, err
}

func (o *Operations) member(ctx context.Context, at models.Place, userID uuid.UUID) (*models.Member, error) {
	return o.DB.GetMember(ctx, db.GetMemberParams{
		OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID, UserID: userID,
	})
}

func (o *Operations) setRole(ctx context.Context, at models.Place, userID uuid.UUID, role models.Role) (*models.Member, error) {
	before, err := o.changeable(ctx, at, userID)
	if err != nil {
		return nil, err
	}
	event := new(audit_log.At(at, audit_log.Event{
		Action: models.AuditMemberRole, Target: &userID, Before: audit_log.Fields{"role": before.Role}, After: audit_log.Fields{"role": role},
	}))
	var member *models.Member
	err = o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) (err error) {
		if role != models.RoleAdmin {
			err = o.revokeInvitations(ctx, at, userID)
			if err != nil {
				return err
			}
		}
		member, err = o.DB.UpdateMemberRole(ctx, db.UpdateMemberRoleParams{
			OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID, UserID: userID, Role: role,
		})
		return err
	})
	return member, err
}

// remove takes someone out. Anyone but the owner may leave by themselves.
func (o *Operations) remove(ctx context.Context, caller *idx.Identity, at models.Place, userID uuid.UUID) error {
	var member *models.Member
	var err error
	if caller.Sub.ID == userID {
		member, err = o.member(ctx, at, userID)
		if err == nil && member.Role == models.RoleOwner {
			err = errs.ErrOwnerStays
		}
	} else {
		_, err = o.changeable(ctx, at, userID)
	}
	if err != nil {
		return err
	}
	event := new(audit_log.At(at, audit_log.Event{Action: models.AuditMemberRemoved, Target: &userID}))
	return o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		err := o.revokeInvitations(ctx, at, userID)
		if err != nil {
			return err
		}
		return o.DB.DeleteMember(ctx, db.DeleteMemberParams{
			OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID, UserID: userID,
		})
	})
}

// revokeInvitations takes back what someone offered while they could.
func (o *Operations) revokeInvitations(ctx context.Context, at models.Place, userID uuid.UUID) error {
	return o.DB.RevokeInvitationsBy(ctx, db.RevokeInvitationsByParams{
		OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID, InvitedBy: userID,
	})
}
