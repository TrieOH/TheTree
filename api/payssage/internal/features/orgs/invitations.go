package orgs

import (
	"context"
	"payssage/errs"
	"payssage/internal/audit"
	"payssage/internal/notify"
	"payssage/internal/sqlc"
	"payssage/models"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/values"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/backend/identityx"
)

const (
	invitationTTL = 7 * 24 * time.Hour
	// invitationsPerDay keeps one organization from using up everyone's email.
	invitationsPerDay = 20
)

// CreateInvitation asks someone to join. It answers the same whether the
// address has an account or not.
func (o *Operations) CreateInvitation(ctx context.Context, organizationID uuid.UUID, email values.Email, role models.OrganizationRole) (*models.Invitation, error) {
	ident, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	event := audit.Event{Action: models.AuditMemberInvited, OrganizationID: &organizationID, After: audit.Fields{"role": role}}
	var invitation *models.Invitation
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		recent, err := o.DB.CountRecentInvitations(ctx, organizationID)
		if err != nil {
			return err
		}
		if recent >= invitationsPerDay {
			return errs.ErrTooManyInvitations
		}
		err = o.DB.ExpireInvitations(ctx, organizationID) // so an old one doesn't keep a new one out
		if err != nil {
			return err
		}
		invitation, err = o.DB.CreateInvitation(ctx, sqlc.CreateInvitationParams{
			OrganizationID: organizationID, Email: string(email), Role: role,
			InvitedBy: ident.Sub.ID, ExpiresAt: time.Now().Add(invitationTTL),
		})
		if err != nil {
			return err
		}
		event.Target = &invitation.ID // and never the address
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return nil, err
	}
	notify.Enqueue(ctx, o.Jobs, notify.InvitationArgs{InvitationID: invitation.ID})
	return o.DB.GetInvitation(ctx, invitation.ID)
}

// AddOrganizationMember is how the website asks for an invitation.
func (o *Operations) AddOrganizationMember(ctx context.Context, payload models.AddOrganizationMemberInput) error {
	_, err := o.CreateInvitation(ctx, payload.OrganizationID, payload.ActorEmail, payload.Role)
	return err
}

func (o *Operations) ListInvitations(ctx context.Context, organizationID uuid.UUID) ([]models.Invitation, error) {
	_, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListInvitations(ctx, sqlc.ListInvitationsParams{OrganizationID: &organizationID, Email: nil})
}

func (o *Operations) RevokeInvitation(ctx context.Context, organizationID, invitationID uuid.UUID) error {
	_, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}
	invitation, err := o.DB.GetInvitation(ctx, invitationID)
	if err != nil {
		return err
	}
	if invitation.OrganizationID != organizationID {
		return errs.ErrInvitationNotFound
	}
	event := audit.Event{Action: models.AuditMemberUninvited, OrganizationID: &organizationID, Target: &invitationID}
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		err := o.DB.AnswerInvitation(ctx, sqlc.AnswerInvitationParams{ID: invitationID, Status: models.InvitationRevoked})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	return err
}

// myEmail is the caller's own address. It has to be verified, or anyone could
// sign up with someone else's and take their invitations.
func (o *Operations) myEmail(ctx context.Context, caller *idx.Identity) (uuid.UUID, string, error) {
	actor, err := o.IDX.Actors.GetByID(ctx, caller.Sub.ID)
	if err != nil {
		return uuid.UUID{}, "", err
	}
	if actor.Email == nil || actor.VerifiedAt == nil {
		return uuid.UUID{}, "", identityx.ErrEmailNotVerified
	}
	return actor.ID, strings.ToLower(*actor.Email), nil
}

func (o *Operations) ListMyInvitations(ctx context.Context, caller *idx.Identity) ([]models.Invitation, error) {
	_, email, err := o.myEmail(ctx, caller)
	if err != nil {
		return nil, err
	}
	return o.DB.ListInvitations(ctx, sqlc.ListInvitationsParams{Email: &email})
}

// mine finds an invitation of the caller's. Anyone else's doesn't exist.
func (o *Operations) mine(ctx context.Context, caller *idx.Identity, invitationID uuid.UUID) (uuid.UUID, *models.Invitation, error) {
	me, email, err := o.myEmail(ctx, caller)
	if err != nil {
		return me, nil, err
	}
	invitation, err := o.DB.GetInvitation(ctx, invitationID)
	if err != nil {
		return me, nil, err
	}
	if invitation.Email != email {
		return me, nil, errs.ErrInvitationNotFound
	}
	return me, invitation, nil
}

func (o *Operations) AcceptInvitation(ctx context.Context, caller *idx.Identity, invitationID uuid.UUID) error {
	me, invitation, err := o.mine(ctx, caller, invitationID)
	if err != nil {
		return err
	}
	event := audit.Event{Action: models.AuditMemberJoined, OrganizationID: &invitation.OrganizationID, Target: &me, After: audit.Fields{"role": invitation.Role}}
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		err := o.DB.AnswerInvitation(ctx, sqlc.AnswerInvitationParams{ID: invitationID, Status: models.InvitationAccepted})
		if err != nil {
			return err
		}
		err = o.DB.AddOrganizationMember(ctx, sqlc.AddOrganizationMemberParams{OrganizationID: invitation.OrganizationID, MemberID: me, Role: invitation.Role})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return err
	}
	notify.Enqueue(ctx, o.Jobs, notify.PersonArgs{
		ActorID: invitation.InvitedBy, About: models.NotificationInvitationAccepted, Reference: invitationID,
		Details: models.NotificationDetails{OrganizationID: &invitation.OrganizationID, Name: invitation.OrganizationName},
	})
	return nil
}

func (o *Operations) DeclineInvitation(ctx context.Context, caller *idx.Identity, invitationID uuid.UUID) error {
	_, _, err := o.mine(ctx, caller, invitationID)
	if err != nil {
		return err
	}
	return o.DB.AnswerInvitation(ctx, sqlc.AnswerInvitationParams{ID: invitationID, Status: models.InvitationDeclined})
}
