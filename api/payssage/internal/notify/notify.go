// Package notify tells people what they should know, in the app and by email.
package notify

import (
	"bytes"
	"context"
	_ "embed" // the email's template
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"time"
	"uuid"

	"payssage/models"
	"payssage/ports"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	libjobs "github.com/TrieOH/ts/kit/jobs"
)

const (
	// A seller is worth a look past this share of refunds, once there are
	// enough sales to tell.
	highRefundPercent = 20
	highRefundSales   = 20
)

type Deps struct {
	Notifications ports.NotificationRepo
	Wallets       ports.WalletRepo
	IDX           *idx.Client
	Email         email.Sender
	Jobs          libjobs.Enqueuer
	AppURL        string
}

type Notifier struct{ Deps }

func New(d Deps) *Notifier { return &Notifier{Deps: d} }

// WalletArgs tells the people of a wallet. It is a job, so a payment never
// waits for it or fails with it.
type WalletArgs struct {
	WalletID  uuid.UUID               `json:"wallet_id"`
	About     models.NotificationKind `json:"about"`
	Reference uuid.UUID               `json:"reference"`
}

func (WalletArgs) Kind() string { return "notification.wallet" }

func (n *Notifier) Wallet(ctx context.Context, args WalletArgs) error {
	// Sellers and endpoints can break again another day.
	occasion := ""
	switch args.About { //nolint:exhaustive // the others happen once
	case models.NotificationSellerDisconnected, models.NotificationWebhookFailing:
		occasion = time.Now().UTC().Format(time.DateOnly)
	case models.NotificationHighRefunds:
		rate, err := n.Notifications.RefundRate(ctx, args.Reference)
		if err != nil || rate.Paid < highRefundSales || rate.Refunded*100 < rate.Paid*highRefundPercent {
			return ignoreGone(err)
		}
		args.Reference = rate.SellerID
		occasion = time.Now().UTC().Format("2006-01")
	}
	wallet, err := n.Wallets.GetByID(ctx, args.WalletID)
	if err != nil {
		return ignoreGone(err)
	}
	people, err := n.Notifications.ListWalletNotified(ctx, wallet.ID)
	for _, person := range people {
		err = errors.Join(err, n.Person(ctx, models.Notification{
			ActorID: person, Kind: args.About, ReferenceID: args.Reference, Occasion: occasion,
			Details: models.NotificationDetails{WalletID: &wallet.ID, Name: wallet.Name},
		}))
	}
	return err
}

// Person saves a notification and queues its email, once per occasion.
func (n *Notifier) Person(ctx context.Context, notification models.Notification) error {
	created, err := n.Notifications.Create(ctx, notification)
	if err != nil {
		return ignoreGone(err)
	}
	return n.Jobs.Enqueue(ctx, EmailArgs{NotificationID: created.ID})
}

func ignoreGone(err error) error {
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	return err
}

type EmailArgs struct {
	NotificationID uuid.UUID `json:"notification_id"`
}

func (EmailArgs) Kind() string { return "notification.email" }

// SendEmail sends a notification to its person. Payssage doesn't keep email
// addresses, so it asks IdentityX for it.
func (n *Notifier) SendEmail(ctx context.Context, args EmailArgs) error {
	notification, err := n.Notifications.Get(ctx, args.NotificationID)
	if err != nil {
		return ignoreGone(err)
	}
	actor, err := n.IDX.Actors.GetByID(ctx, notification.ActorID)
	var answer *idx.APIError
	if errors.As(err, &answer) && answer.StatusCode == http.StatusNotFound {
		return nil // the account is gone
	}
	if err != nil {
		return err
	}
	if actor.Email == nil {
		return nil // a service, not a person
	}
	msg, err := n.render(notification)
	if err != nil {
		return err
	}
	msg.To = []string{*actor.Email}
	return n.Email.Send(ctx, msg)
}

//go:embed email.html
var emailHTML string

var emailTemplate = template.Must(template.New("email").Parse(emailHTML))

func (n *Notifier) render(notification *models.Notification) (email.Message, error) {
	name := notification.Details.Name
	title, text := words(notification.Kind, name)
	var body bytes.Buffer
	err := emailTemplate.Execute(&body, struct{ Title, Text, Name, Link string }{title, text, name, n.AppURL})
	return email.Message{Subject: title, Body: body.String(), HTML: true}, err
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
	}
	return "News about " + name, "Open Payssage to see it."
}
