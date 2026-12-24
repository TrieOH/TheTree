package notifications

import (
	"context"
	"uuid"

	"IdentityX/internal/sqlc"
	"IdentityX/models"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

type Deps struct {
	DB *sqlc.DB
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListMyNotifications(ctx context.Context, caller *models.Identity, in models.ListNotificationsInput) (*models.NotificationList, error) {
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

	items, err := o.DB.ListNotificationsForActor(ctx, sqlc.ListNotificationsForActorParams{
		ActorID:    caller.Sub.ID,
		UnreadOnly: unreadOnly,
		Kind:       in.Kind,
		Lim:        limit,
		Off:        offset,
	})
	if err != nil {
		return nil, err
	}

	unreadCount, err := o.DB.CountUnreadNotificationsForActor(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}

	return &models.NotificationList{
		Items:       items,
		UnreadCount: unreadCount,
	}, nil
}

func (o *Operations) MarkNotificationRead(ctx context.Context, caller *models.Identity, notificationID uuid.UUID) (*models.Notification, error) {
	return o.DB.MarkNotificationRead(ctx, sqlc.MarkNotificationReadParams{ID: notificationID, ActorID: caller.Sub.ID})
}

func (o *Operations) MarkAllNotificationsRead(ctx context.Context, caller *models.Identity) error {
	return o.DB.MarkAllNotificationsRead(ctx, caller.Sub.ID)
}
