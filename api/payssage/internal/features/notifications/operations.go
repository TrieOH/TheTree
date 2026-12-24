package notifications

import (
	"context"
	"payssage/errs"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"
)

type Deps struct {
	Notifications ports.NotificationRepo
	Authz         *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListMyNotifications(ctx context.Context, in models.ListNotificationsInput) (*models.NotificationList, error) {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return nil, err
	}
	page, err := models.NewPage(in.Limit, func(n *models.Notification) uuid.UUID { return n.ID }, func(limit int) ([]models.Notification, error) {
		return o.Notifications.List(ctx, ident.Sub.ID, in.Unread != nil && *in.Unread, in.Cursor, limit)
	})
	if err != nil {
		return nil, err
	}
	unread, err := o.Notifications.CountUnread(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	return &models.NotificationList{Page: *page, UnreadCount: unread}, nil
}

func (o *Operations) ReadNotification(ctx context.Context, notificationID uuid.UUID) error {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return err
	}
	read, err := o.Notifications.Read(ctx, ident.Sub.ID, &notificationID)
	if err == nil && read == 0 {
		return errs.ErrNotificationNotFound
	}
	return err
}

func (o *Operations) ReadAllNotifications(ctx context.Context) error {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return err
	}
	_, err = o.Notifications.Read(ctx, ident.Sub.ID, nil)
	return err
}
