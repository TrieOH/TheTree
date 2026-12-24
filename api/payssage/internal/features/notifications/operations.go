package notifications

import (
	"context"
	"payssage/errs"
	"payssage/internal/sqlc"
	"payssage/models"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB *sqlc.DB
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListMyNotifications(ctx context.Context, caller *idx.Identity, in models.ListNotificationsInput) (*models.NotificationList, error) {
	page, err := models.NewPage(in.Limit, func(n *models.Notification) uuid.UUID { return n.ID }, func(limit int) ([]models.Notification, error) {
		return o.DB.ListNotifications(ctx, sqlc.ListNotificationsParams{ActorID: caller.Sub.ID, UnreadOnly: in.Unread != nil && *in.Unread, Cursor: in.Cursor, MaxRows: limit})
	})
	if err != nil {
		return nil, err
	}
	unread, err := o.DB.CountUnreadNotifications(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}
	return &models.NotificationList{Page: *page, UnreadCount: unread}, nil
}

func (o *Operations) ReadNotification(ctx context.Context, caller *idx.Identity, notificationID uuid.UUID) error {
	read, err := o.DB.ReadNotifications(ctx, sqlc.ReadNotificationsParams{ActorID: caller.Sub.ID, ID: &notificationID})
	if err == nil && read == 0 {
		return errs.ErrNotificationNotFound
	}
	return err
}

func (o *Operations) ReadAllNotifications(ctx context.Context, caller *idx.Identity) error {
	_, err := o.DB.ReadNotifications(ctx, sqlc.ReadNotificationsParams{ActorID: caller.Sub.ID})
	return err
}
