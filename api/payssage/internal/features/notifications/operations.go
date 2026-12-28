package notifications

import (
	"context"
	"uuid"

	"payssage/gen/db"
	"payssage/gen/errs"
	"payssage/gen/jobs"
	"payssage/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/email"
)

type Deps struct {
	DB *db.DB
	// IDX knows people's addresses. Payssage doesn't keep them.
	IDX   *idx.Client
	Email email.Sender
	Queue *jobs.Queue
	// AppURL is the website, where emails point to.
	AppURL string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListMyNotifications(ctx context.Context, caller *idx.Identity, unread *bool, cursor *uuid.UUID, limit *int) (*models.NotificationList, error) {
	page, err := models.NewPage(limit, func(n *models.Notification) uuid.UUID { return n.ID }, func(limit int) ([]models.Notification, error) {
		return o.DB.ListNotifications(ctx, db.ListNotificationsParams{ActorID: caller.Sub.ID, UnreadOnly: unread != nil && *unread, Cursor: cursor, MaxRows: limit})
	})
	if err != nil {
		return nil, err
	}
	unreadCount, err := o.DB.CountUnreadNotifications(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}
	return &models.NotificationList{Page: *page, UnreadCount: unreadCount}, nil
}

func (o *Operations) ReadNotification(ctx context.Context, caller *idx.Identity, notificationID uuid.UUID) error {
	read, err := o.DB.ReadNotifications(ctx, db.ReadNotificationsParams{ActorID: caller.Sub.ID, ID: &notificationID})
	if err == nil && read == 0 {
		return errs.ErrNotificationNotFound
	}
	return err
}

func (o *Operations) ReadAllNotifications(ctx context.Context, caller *idx.Identity) error {
	_, err := o.DB.ReadNotifications(ctx, db.ReadNotificationsParams{ActorID: caller.Sub.ID})
	return err
}
