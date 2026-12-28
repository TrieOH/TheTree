// Package invitations is how people join an organization, a namespace, a
// group or a form. Nobody is in until they accept.
package invitations

import (
	"context"
	"errors"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/gen/jobs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/notifications"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/email"
)

const (
	daysOpen = 7
	// perDay keeps one person from using up everyone's email.
	perDay = 20
)

type Deps struct {
	DB       *db.DB
	Authz    *authz.Service
	Audit    *audit_log.Log
	Accounts identityx.Accounts
	Queue    *jobs.Queue
	Email    email.Sender
	AppURL   string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// invite answers the same whether the address has an account or not.
func (o *Operations) invite(ctx context.Context, at models.Place, body models.InviteInput) (*models.Invitation, error) {
	caller, err := o.Authz.At(ctx, at, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	address := string(body.Email.Normalize())
	event := new(audit_log.At(at, audit_log.Event{Action: models.AuditMemberInvited, After: audit_log.Fields{"role": body.Role}}))
	var id uuid.UUID
	err = o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		today, err := o.DB.CountInvitationsToday(ctx, caller.ID)
		if err != nil {
			return err
		}
		if today >= perDay {
			return errs.ErrTooManyInvitations
		}
		err = o.DB.ExpireInvitation(ctx, address)
		if err != nil {
			return err
		}
		id, err = o.DB.CreateInvitation(ctx, db.CreateInvitationParams{
			OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID,
			Email: address, Role: body.Role, InvitedBy: caller.ID, ExpiresAt: time.Now().AddDate(0, 0, daysOpen),
		})
		if err != nil {
			return err
		}
		event.Target = &id // and never the address
		return o.Queue.InvitationEmail(ctx, models.InvitationEmail{InvitationID: id})
	})
	if err != nil {
		return nil, err
	}
	return o.DB.GetInvitation(ctx, id)
}

func (o *Operations) list(ctx context.Context, at models.Place) ([]models.Invitation, error) {
	_, err := o.Authz.At(ctx, at, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListInvitations(ctx, db.ListInvitationsParams{
		OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID,
	})
}

func (o *Operations) RevokeInvitation(ctx context.Context, invitationID uuid.UUID) error {
	invitation, err := o.DB.GetInvitation(ctx, invitationID)
	if err != nil {
		return err
	}
	_, err = o.Authz.At(ctx, invitation.Place(), models.RoleAdmin)
	if err != nil {
		return err
	}
	event := new(audit_log.At(invitation.Place(), audit_log.Event{Action: models.AuditMemberUninvited, Target: &invitationID}))
	return o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		return o.DB.AnswerInvitation(ctx, db.AnswerInvitationParams{ID: invitationID, Status: models.InvitationRevoked})
	})
}

// address is the caller's own. It has to be verified, or anyone could sign up
// with someone else's and take their invitations.
func (o *Operations) address(ctx context.Context, caller *idx.Identity) (string, error) {
	actor, err := o.Accounts.GetByID(ctx, caller.Sub.ID)
	if err != nil && !errors.Is(err, identityx.ErrNoAccount) {
		return "", err
	}
	if err != nil || identityx.VerifiedEmail(actor) == "" {
		return "", identityx.ErrEmailNotVerified
	}
	return identityx.VerifiedEmail(actor), nil
}

func (o *Operations) ListMyInvitations(ctx context.Context, caller *idx.Identity) ([]models.Invitation, error) {
	address, err := o.address(ctx, caller)
	if err != nil {
		return nil, err
	}
	return o.DB.ListInvitations(ctx, db.ListInvitationsParams{Email: &address})
}

// mine is an invitation of the caller's. Anyone else's doesn't exist.
func (o *Operations) mine(ctx context.Context, caller *idx.Identity, invitationID uuid.UUID) (*models.Invitation, error) {
	address, err := o.address(ctx, caller)
	if err != nil {
		return nil, err
	}
	invitation, err := o.DB.GetInvitation(ctx, invitationID)
	if err != nil {
		return nil, err
	}
	if invitation.Email != address {
		return nil, errs.ErrInvitationNotFound
	}
	return invitation, nil
}

func (o *Operations) AcceptInvitation(ctx context.Context, caller *idx.Identity, invitationID uuid.UUID) error {
	invitation, err := o.mine(ctx, caller, invitationID)
	if err != nil {
		return err
	}
	at := invitation.Place()
	event := new(audit_log.At(at, audit_log.Event{Action: models.AuditMemberJoined, Target: &caller.Sub.ID, After: audit_log.Fields{"role": invitation.Role}}))
	err = o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		err := o.DB.AnswerInvitation(ctx, db.AnswerInvitationParams{ID: invitationID, Status: models.InvitationAccepted})
		if err != nil {
			return err
		}
		return o.DB.AddMember(ctx, db.AddMemberParams{
			OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID,
			UserID: caller.Sub.ID, Role: invitation.Role, AddedBy: &invitation.InvitedBy,
		})
	})
	if err != nil {
		return err
	}
	notifications.Queued(ctx, o.Queue.NotificationPerson(ctx, models.PersonNotice{UserID: invitation.InvitedBy,
		Kind: models.NotificationInvitationAccepted, ReferenceID: invitation.ID, Details: models.NotificationDetails{Name: invitation.PlaceName}}))
	return nil
}

func (o *Operations) DeclineInvitation(ctx context.Context, caller *idx.Identity, invitationID uuid.UUID) error {
	_, err := o.mine(ctx, caller, invitationID)
	if err != nil {
		return err
	}
	return o.DB.AnswerInvitation(ctx, db.AnswerInvitationParams{ID: invitationID, Status: models.InvitationDeclined})
}
