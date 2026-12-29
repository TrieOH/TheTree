package invitations

import (
	"context"
	"errors"
	"strings"

	"Informd/assets"
	"Informd/gen/errs"
	"Informd/models"

	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.On("invitation.email", o.SendInvitation)}
}

// SendInvitation emails an invitation, unless it was answered or taken back
// meanwhile.
func (o *Operations) SendInvitation(ctx context.Context, args models.InvitationEmail) error {
	invitation, err := o.DB.GetInvitation(ctx, args.InvitationID)
	if errors.Is(err, errs.ErrInvitationNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if invitation.Status != models.InvitationPending {
		return nil
	}
	err = o.tellAccount(ctx, invitation)
	if err != nil {
		return err
	}
	place := kind(invitation.Place()) + " " + strings.Join(strings.Fields(invitation.PlaceName), " ") // on one line, for the subject
	role := "a member"
	if invitation.Role == models.RoleAdmin {
		role = "an admin"
	}
	body, err := assets.Emails.Render("invitation.html", assets.InvitationEmail{
		Place: place, Role: role, Link: o.AppURL + "/invitations/" + invitation.ID.String(), Days: daysOpen,
	})
	if err != nil {
		return err
	}
	return o.Email.Send(ctx, email.Message{To: []string{invitation.Email}, Subject: "You're invited to " + place, Body: body, HTML: true})
}

// tellAccount shows an invitation in the app too, to someone who already has
// an account with that address.
func (o *Operations) tellAccount(ctx context.Context, invitation *models.Invitation) error {
	actor, err := o.Accounts.GetByEmail(ctx, invitation.Email)
	if errors.Is(err, identityx.ErrNoAccount) {
		return nil
	}
	if err != nil || identityx.VerifiedEmail(actor) != invitation.Email {
		return err
	}
	return o.Queue.NotificationPerson(ctx, models.PersonNotice{UserID: actor.ID,
		Kind: models.NotificationInvitation, ReferenceID: invitation.ID, Details: models.NotificationDetails{Name: invitation.PlaceName}})
}

func kind(at models.Place) string {
	switch {
	case at.OrganizationID != nil:
		return "the organization"
	case at.NamespaceID != nil:
		return "the namespace"
	case at.GroupID != nil:
		return "the group"
	default:
		return "the form"
	}
}
