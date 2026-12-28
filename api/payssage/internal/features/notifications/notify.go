// Package notifications tells people what they should know, in the app and by email.
package notifications

import (
	"context"
	"embed"
	_ "embed" // the email's template
	"errors"
	"fmt"
	"net/http"
	"time"

	"payssage/gen/db"
	"payssage/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

const (
	// A seller is worth a look past this share of refunds, once there are
	// enough sales to tell.
	highRefundPercent = 20
	highRefundSales   = 20
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{
		jobs.On("notification.wallet", o.TellWallet),
		jobs.On("notification.person", o.TellPerson),
		jobs.On("notification.invitation", o.Invite),
		jobs.On("notification.email", o.SendEmail),
	}
}

// TellWallet tells the people of a wallet. It is a job, so a payment never
// waits for it or fails with it.
func (o *Operations) TellWallet(ctx context.Context, args models.WalletNotice) error {
	// Sellers and endpoints can break again another day.
	occasion := ""
	switch args.About { //nolint:exhaustive // the others happen once
	case models.NotificationSellerDisconnected, models.NotificationWebhookFailing, models.NotificationDeleted:
		occasion = time.Now().UTC().Format(time.DateOnly)
	case models.NotificationHighRefunds:
		rate, err := o.DB.SellerRefundRate(ctx, args.Reference)
		if err != nil || rate.Paid < highRefundSales || rate.Refunded*100 < rate.Paid*highRefundPercent {
			return ignoreGone(err)
		}
		args.Reference = rate.SellerID
		occasion = time.Now().UTC().Format("2006-01")
	}
	wallet, err := o.DB.GetWalletByID(ctx, args.WalletID)
	if err != nil {
		return ignoreGone(err)
	}
	people, err := o.DB.ListWalletNotified(ctx, wallet.ID)
	for _, person := range people {
		err = errors.Join(err, o.Person(ctx, models.Notification{
			ActorID: person, Kind: args.About, ReferenceID: args.Reference, Occasion: occasion,
			Details: models.NotificationDetails{WalletID: &wallet.ID, Name: wallet.Name},
		}))
	}
	return err
}

// Person saves a notification and queues its email, once per occasion.
func (o *Operations) Person(ctx context.Context, notification models.Notification) error {
	created, err := o.DB.CreateNotification(ctx, db.CreateNotificationParams{
		ActorID: notification.ActorID, Kind: notification.Kind, ReferenceID: notification.ReferenceID, Details: notification.Details, Occasion: notification.Occasion,
	})
	if err != nil || created == nil { // they were told already
		return err
	}
	return o.Queue.NotificationEmail(ctx, models.NotificationEmail{NotificationID: created.ID})
}

func (o *Operations) TellPerson(ctx context.Context, args models.PersonNotice) error {
	occasion := ""
	if args.Again {
		occasion = time.Now().UTC().Format(time.DateOnly)
	}
	return o.Person(ctx, models.Notification{ActorID: args.ActorID, Kind: args.About, ReferenceID: args.Reference, Details: args.Details, Occasion: occasion})
}

// Queued logs a notice that couldn't be queued, and no more: what it tells
// about happened anyway.
func Queued(ctx context.Context, err error) {
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "notification not queued", telemetry.Err(err))
	}
}

// Invite sends an invitation: in the app and by email to someone with an
// account, and only by email to anyone else.
func (o *Operations) Invite(ctx context.Context, args models.InvitationNotice) error {
	invitation, err := o.DB.GetInvitation(ctx, args.InvitationID)
	if err != nil || invitation.Status != models.InvitationPending {
		return ignoreGone(err)
	}
	notification := models.Notification{
		Kind: models.NotificationInvitation, ReferenceID: invitation.ID,
		Details: models.NotificationDetails{OrganizationID: &invitation.OrganizationID, Name: invitation.OrganizationName},
	}
	actor, err := o.IDX.Actors.GetByEmail(ctx, invitation.Email)
	if noAccount(err) {
		return o.send(ctx, &notification, invitation.Email)
	}
	if err != nil {
		return err
	}
	notification.ActorID = actor.ID
	return o.Person(ctx, notification)
}

func noAccount(err error) bool {
	var answer *idx.APIError
	return errors.As(err, &answer) && answer.StatusCode == http.StatusNotFound
}

func ignoreGone(err error) error {
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	return err
}

// SendEmail sends a notification to its person. Payssage doesn't keep email
// addresses, so it asks IdentityX for it.
func (o *Operations) SendEmail(ctx context.Context, args models.NotificationEmail) error {
	notification, err := o.DB.GetNotification(ctx, args.NotificationID)
	if err != nil {
		return ignoreGone(err)
	}
	actor, err := o.IDX.Actors.GetByID(ctx, notification.ActorID)
	if noAccount(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if actor.Email == nil {
		return nil // a service, not a person
	}
	return o.send(ctx, notification, *actor.Email)
}

//go:embed email.html
var files embed.FS

var emails = email.NewRenderer(files, "*.html")

func (o *Operations) send(ctx context.Context, notification *models.Notification, to string) error {
	name := notification.Details.Name
	title, text := words(notification.Kind, name)
	body, err := emails.Render("email.html", struct{ Title, Text, Name, Link string }{title, text, name, o.AppURL})
	if err != nil {
		return err
	}
	return o.Email.Send(ctx, email.Message{To: []string{to}, Subject: title, Body: body, HTML: true})
}

func words(kind models.NotificationKind, name string) (title, text string) {
	switch kind {
	case models.NotificationSellerDisconnected:
		return "A seller of " + name + " was disconnected",
			"Payssage can't reach the account of one of your sellers any more. New payments for them are refused until they connect again."
	case models.NotificationWebhookFailing:
		return "Webhooks of " + name + " are failing",
			"Your app didn't take a webhook after many tries, so it may not know about a payment. Check the endpoint, and then send the failed ones again."
	case models.NotificationDisputeOpened:
		return "A payment of " + name + " was disputed",
			"A buyer asked their bank for the money back. The seller has to answer on the provider's own site, and there is a deadline."
	case models.NotificationDisputeLost:
		return "A dispute of " + name + " was lost", "The buyer's bank took the money of the payment back."
	case models.NotificationHighRefunds:
		return "Many refunds in " + name,
			fmt.Sprintf("One of your sellers refunded more than %d%% of their sales in the last 30 days.", highRefundPercent)
	case models.NotificationInvitation:
		return "You were invited to " + name,
			"Sign in to Payssage with this email address to accept or decline. If you don't have an account yet, create one with it first. The invitation is good for 7 days."
	case models.NotificationInvitationAccepted:
		return "Someone joined " + name, "An invitation you sent was accepted."
	case models.NotificationTransferOffered:
		return "You were offered " + name, "Its owner wants to hand it over to you. Nothing changes until you accept. The offer is good for 7 days."
	case models.NotificationDeleted:
		return name + " was deleted", "It is off now. Its owner can restore it for 30 days, and then everything is erased for good."
	case models.NotificationTransferAccepted:
		return name + " was handed over", "What you offered was accepted."
	case models.NotificationReplaceKeys:
		return "Replace the keys of " + name,
			"This wallet is yours now. Its old keys still work, so nothing stops, but its old owner may have them. Create new keys, put them in your app, and then revoke the old ones."
	}
	return "News about " + name, "Open Payssage to see it."
}
