// Package notifications is the notifications feature: its repo, handlers and
// operations. Build wires it.
package notifications

import (
	"context"
	"uuid"

	"IdentityX/models"
	"IdentityX/ports"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

type Deps struct {
	Notifications ports.NotificationRepo
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListMyNotifications(ctx context.Context, in models.ListNotificationsInput) (*models.NotificationList, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	unreadOnly := in.Unread != nil && *in.Unread
	limit := defaultListLimit
	if in.Limit != nil {
		limit = *in.Limit
		if limit <= 0 {
			limit = defaultListLimit
		} else if limit > maxListLimit {
			limit = maxListLimit
		}
	}
	offset := 0
	if in.Offset != nil && *in.Offset > 0 {
		offset = *in.Offset
	}

	items, err := o.Notifications.ListForActor(ctx, ident.Sub.ID, unreadOnly, in.Kind, limit, offset)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = make([]models.Notification, 0)
	}

	unreadCount, err := o.Notifications.CountUnreadForActor(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}

	return &models.NotificationList{
		Items:       items,
		UnreadCount: unreadCount,
	}, nil
}

func (o *Operations) MarkNotificationRead(ctx context.Context, notificationID uuid.UUID) (*models.Notification, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.Notifications.MarkRead(ctx, notificationID, ident.Sub.ID)
}

func (o *Operations) MarkAllNotificationsRead(ctx context.Context) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}
	return o.Notifications.MarkAllRead(ctx, ident.Sub.ID)
}
