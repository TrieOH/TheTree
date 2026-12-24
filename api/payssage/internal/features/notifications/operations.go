package notifications

import (
	"context"
	"payssage/errs"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"
)

const (
	defaultLimit = 20
	maxLimit     = 100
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
	limit := defaultLimit
	if in.Limit != nil {
		limit = min(max(*in.Limit, 1), maxLimit)
	}
	// One more than asked for, to know if there are others.
	items, err := o.Notifications.List(ctx, ident.Sub.ID, in.Unread != nil && *in.Unread, in.Cursor, limit+1)
	if err != nil {
		return nil, err
	}
	unread, err := o.Notifications.CountUnread(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	list := &models.NotificationList{Items: items, UnreadCount: unread}
	if len(items) > limit {
		list.Items = items[:limit]
		list.NextCursor = &items[limit-1].ID
	}
	return list, nil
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
