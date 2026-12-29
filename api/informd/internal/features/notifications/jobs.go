package notifications

import (
	"context"
	"errors"
	"strings"
	"time"

	"Informd/assets"
	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/models"

	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// Today is the occasion of something that is told once a day.
func Today() string { return time.Now().UTC().Format(time.DateOnly) }

// Queued logs a notice that couldn't be queued, and no more: what it tells of
// happened anyway.
func Queued(ctx context.Context, err error) {
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "notification not queued", telemetry.Err(err))
	}
}

func (o *Operations) Jobs() jobs.List {
	return jobs.List{
		jobs.On("notification.place", o.TellPlace),
		jobs.On("notification.person", o.TellPerson),
		jobs.On("notification.address", o.TellAddress),
		jobs.On("notification.email", o.SendEmail),
		jobs.Daily("notifications.responses", o.TellFollowers),
		jobs.Daily("notifications.cleanup", o.DeleteOld),
	}
}

func (o *Operations) DeleteOld(ctx context.Context) error { return o.DB.DeleteOldNotifications(ctx) }

// TellPlace tells the admins of a place, or of what it's in when it has none.
func (o *Operations) TellPlace(ctx context.Context, args models.PlaceNotice) error {
	at := args.Place
	admins, err := o.DB.ListAdminsNear(ctx, db.ListAdminsNearParams{OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID})
	for _, admin := range admins {
		err = errors.Join(err, o.TellPerson(ctx, models.PersonNotice{UserID: admin, Notice: args.Notice}))
	}
	return err
}

// byEmail are the ones that can't wait until someone opens Informd. An
// invitation already has an email of its own.
var byEmail = map[models.NotificationKind]bool{
	models.NotificationFormBlocked: true, models.NotificationWebhookFailing: true,
	models.NotificationTransferOffered: true, models.NotificationReplaceKeys: true, models.NotificationDeleted: true,
}

// TellPerson saves a notification, and queues its email if it has one. Told
// again, it does nothing.
func (o *Operations) TellPerson(ctx context.Context, args models.PersonNotice) error {
	created, err := o.DB.CreateNotification(ctx, db.CreateNotificationParams{
		UserID: args.UserID, Kind: args.Kind, ReferenceID: args.ReferenceID, Details: args.Details, Occasion: args.Occasion,
	})
	if err != nil || created == nil || !byEmail[args.Kind] {
		return err
	}
	return o.Queue.NotificationEmail(ctx, models.NotificationEmail{NotificationID: created.ID})
}

// TellAddress tells whoever has an address, in the app too when they have an
// account.
func (o *Operations) TellAddress(ctx context.Context, args models.AddressNotice) error {
	actor, err := o.Accounts.GetByEmail(ctx, args.Email)
	if err != nil && !errors.Is(err, identityx.ErrNoAccount) {
		return err
	}
	if err == nil && identityx.VerifiedEmail(actor) != "" {
		return o.TellPerson(ctx, models.PersonNotice{UserID: actor.ID, Notice: args.Notice})
	}
	return o.send(ctx, args.Email, &models.Notification{Kind: args.Kind, ReferenceID: args.ReferenceID, Details: args.Details})
}

// TellFollowers tells everyone who follows a form how many responses it got
// yesterday. Who can't see the form any more hears nothing.
func (o *Operations) TellFollowers(ctx context.Context) error {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	yesterday := today.AddDate(0, 0, -1)
	news, err := o.DB.ListNewResponses(ctx, db.ListNewResponsesParams{Since: &yesterday, Until: &today})
	if err != nil {
		return err
	}
	for _, n := range news {
		role, failed := o.Authz.RoleOf(ctx, models.AtForm(n.FormID), n.UserID)
		if failed == nil && role == "" {
			failed = o.DB.UnfollowForm(ctx, db.UnfollowFormParams{FormID: n.FormID, UserID: n.UserID})
		} else if failed == nil {
			failed = o.TellPerson(ctx, models.PersonNotice{UserID: n.UserID,
				Kind: models.NotificationNewResponses, ReferenceID: n.FormID, Occasion: yesterday.Format(time.DateOnly),
				Details: models.NotificationDetails{Name: n.Title, Count: n.Count}})
		}
		err = errors.Join(err, failed)
	}
	return err
}

// SendEmail emails a notification to its person, if their address was checked.
func (o *Operations) SendEmail(ctx context.Context, args models.NotificationEmail) error {
	notification, err := o.DB.GetNotification(ctx, args.NotificationID)
	if errors.Is(err, errs.ErrNotificationNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	actor, err := o.Accounts.GetByID(ctx, notification.UserID)
	if errors.Is(err, identityx.ErrNoAccount) {
		return nil
	}
	if err != nil {
		return err
	}
	address := identityx.VerifiedEmail(actor)
	if address == "" {
		return nil
	}
	return o.send(ctx, address, notification)
}

func (o *Operations) send(ctx context.Context, address string, notification *models.Notification) error {
	notice := o.words(notification)
	body, err := assets.Emails.Render("notice.html", notice)
	if err != nil {
		return err
	}
	return o.Email.Send(ctx, email.Message{To: []string{address}, Subject: notice.Title, Body: body, HTML: true})
}

func (o *Operations) words(n *models.Notification) assets.NoticeEmail {
	name := strings.Join(strings.Fields(n.Details.Name), " ") // on one line, for the subject
	switch n.Kind {                                           //nolint:exhaustive // the others have no email
	case models.NotificationFormBlocked:
		return assets.NoticeEmail{
			Title: "Your form was blocked: " + name, Text: "Nobody can answer it for now. The reason: " + n.Details.Reason,
			Link: o.AppURL + "/forms/" + n.ReferenceID.String(), Button: "See the form", Small: "If you think this is wrong, write to " + o.StaffEmail + ".",
		}
	case models.NotificationTransferOffered:
		return assets.NoticeEmail{
			Title: "You were offered " + name, Text: "Its owner wants to hand it over to you. Nothing changes until you accept. The offer is good for 7 days.",
			Link: o.AppURL + "/transfers/" + n.ReferenceID.String(), Button: "See the offer", Small: "No account yet? Create one with this address first.",
		}
	case models.NotificationDeleted:
		return assets.NoticeEmail{
			Title: name + " was deleted", Text: "It's off now. It can be restored for 30 days, and then it's erased for good, with its responses.",
			Link: o.AppURL + "/deleted", Button: "See what was deleted",
		}
	case models.NotificationReplaceKeys:
		return assets.NoticeEmail{
			Title: "Replace the app keys of " + name,
			Text:  "It's yours now. Its app keys and webhooks still work, so nothing stops, but its old owner may have them. Make new keys, put them in your app, and then revoke the old ones.",
			Link:  o.AppURL, Button: "Open Informd",
		}
	case models.NotificationWebhookFailing:
		return assets.NoticeEmail{
			Title: "A webhook is failing: " + name,
			Text:  "Your app didn't take an event after many tries, so it may not know about a response. Fix it, and then send the failed ones again.",
			Link:  o.AppURL, Button: "Open Informd", Small: "You hear of each webhook once a day at most.",
		}
	}
	return assets.NoticeEmail{Title: "News about " + name, Text: "Open Informd to see it.", Link: o.AppURL, Button: "Open Informd"}
}
