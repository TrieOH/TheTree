package orgs

import (
	"context"
	"log/slog"
	"payssage/errs"
	"payssage/internal/audit"
	"payssage/internal/notify"
	"payssage/models"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/backend/identityx"
)

const (
	invitationTTL = 7 * 24 * time.Hour
	// invitationsPerDay keeps one organization from using up everyone's email.
	invitationsPerDay = 20
)

// CreateInvitation asks someone to join. It answers the same whether the
// address has an account or not.
func (o *Operations) CreateInvitation(ctx context.Context, organizationID uuid.UUID, email string, role models.OrganizationRole) (*models.Invitation, error) {
	ident, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	var invitation *models.Invitation
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		recent, err := o.Invitations.CountRecent(ctx, organizationID)
		if err != nil {
			return err
		}
		if recent >= invitationsPerDay {
			return errs.ErrTooManyInvitations
		}
		invitation, err = o.Invitations.Create(ctx, models.Invitation{
			OrganizationID: organizationID, Email: strings.ToLower(strings.TrimSpace(email)), Role: role,
			InvitedBy: ident.Sub.ID, ExpiresAt: time.Now().Add(invitationTTL),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	audit.Log(ctx, "member.invite", slog.String("organization_id", organizationID.String()), slog.String("invitation_id", invitation.ID.String()), slog.String("role", string(role)))
	notify.Enqueue(ctx, o.Jobs, notify.InvitationArgs{InvitationID: invitation.ID})
	return o.Invitations.Get(ctx, invitation.ID)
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
	return o.Invitations.ListOpen(ctx, &organizationID, nil)
}

func (o *Operations) RevokeInvitation(ctx context.Context, organizationID, invitationID uuid.UUID) error {
	_, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}
	invitation, err := o.Invitations.Get(ctx, invitationID)
	if err != nil {
		return err
	}
	if invitation.OrganizationID != organizationID {
		return errs.ErrInvitationNotFound
	}
	err = o.Invitations.Answer(ctx, invitationID, models.InvitationRevoked)
	if err != nil {
		return err
	}
	audit.Log(ctx, "member.uninvite", slog.String("organization_id", organizationID.String()), slog.String("invitation_id", invitationID.String()))
	return nil
}

// myEmail is the caller's own address. It has to be verified, or anyone could
// sign up with someone else's and take their invitations.
func (o *Operations) myEmail(ctx context.Context) (uuid.UUID, string, error) {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return uuid.UUID{}, "", err
	}
	actor, err := o.IDX.Actors.GetByID(ctx, ident.Sub.ID)
	if err != nil {
		return uuid.UUID{}, "", err
	}
	if actor.Email == nil || actor.VerifiedAt == nil {
		return uuid.UUID{}, "", identityx.ErrEmailNotVerified
	}
	return actor.ID, strings.ToLower(*actor.Email), nil
}

func (o *Operations) ListMyInvitations(ctx context.Context) ([]models.Invitation, error) {
	_, email, err := o.myEmail(ctx)
	if err != nil {
		return nil, err
	}
	return o.Invitations.ListOpen(ctx, nil, &email)
}

// mine finds an invitation of the caller's. Anyone else's doesn't exist.
func (o *Operations) mine(ctx context.Context, invitationID uuid.UUID) (uuid.UUID, *models.Invitation, error) {
	me, email, err := o.myEmail(ctx)
	if err != nil {
		return me, nil, err
	}
	invitation, err := o.Invitations.Get(ctx, invitationID)
	if err != nil {
		return me, nil, err
	}
	if invitation.Email != email {
		return me, nil, errs.ErrInvitationNotFound
	}
	return me, invitation, nil
}

func (o *Operations) AcceptInvitation(ctx context.Context, invitationID uuid.UUID) error {
	me, invitation, err := o.mine(ctx, invitationID)
	if err != nil {
		return err
	}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Invitations.Answer(ctx, invitationID, models.InvitationAccepted)
		if err != nil {
			return err
		}
		return o.Orgs.AddMember(ctx, models.OrganizationMember{OrganizationID: invitation.OrganizationID, MemberID: me, Role: invitation.Role})
	})
	if err != nil {
		return err
	}
	audit.Log(ctx, "member.join", slog.String("organization_id", invitation.OrganizationID.String()), slog.String("role", string(invitation.Role)))
	notify.Enqueue(ctx, o.Jobs, notify.PersonArgs{
		ActorID: invitation.InvitedBy, About: models.NotificationInvitationAccepted, Reference: invitationID,
		Details: models.NotificationDetails{OrganizationID: &invitation.OrganizationID, Name: invitation.OrganizationName},
	})
	return nil
}

func (o *Operations) DeclineInvitation(ctx context.Context, invitationID uuid.UUID) error {
	_, _, err := o.mine(ctx, invitationID)
	if err != nil {
		return err
	}
	return o.Invitations.Answer(ctx, invitationID, models.InvitationDeclined)
}
