// Package notifications tells people what they should know about their forms,
// in the app and, when it can't wait, by email.
package notifications

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/jobs"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/email"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	// Accounts knows people's addresses. Informd doesn't keep them.
	Accounts identityx.Accounts
	Email    email.Sender
	Queue    *jobs.Queue
	// AppURL is the website, where emails point to.
	AppURL string
	// StaffEmail is who answers for Informd.
	StaffEmail string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListMyNotifications(ctx context.Context, caller *idx.Identity, unread *bool, cursor *uuid.UUID, limit *int) (*models.NotificationList, error) {
	page, err := models.NewPage(limit, func(n *models.Notification) uuid.UUID { return n.ID }, func(limit int) ([]models.Notification, error) {
		return o.DB.ListNotifications(ctx, db.ListNotificationsParams{UserID: caller.Sub.ID, UnreadOnly: unread != nil && *unread, Cursor: cursor, MaxRows: limit})
	})
	if err != nil {
		return nil, err
	}
	count, err := o.DB.CountUnreadNotifications(ctx, caller.Sub.ID)
	return &models.NotificationList{Page: *page, UnreadCount: count}, err
}

func (o *Operations) ReadNotification(ctx context.Context, caller *idx.Identity, notificationID uuid.UUID) error {
	return o.DB.ReadNotification(ctx, db.ReadNotificationParams{UserID: caller.Sub.ID, ID: notificationID})
}

func (o *Operations) ReadAllNotifications(ctx context.Context, caller *idx.Identity) error {
	return o.DB.ReadAllNotifications(ctx, caller.Sub.ID)
}

// FollowForm has the caller told once a day how many responses a form got.
func (o *Operations) FollowForm(ctx context.Context, formID uuid.UUID) error {
	caller, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return err
	}
	return o.DB.FollowForm(ctx, db.FollowFormParams{FormID: formID, UserID: caller.ID})
}

func (o *Operations) UnfollowForm(ctx context.Context, caller *idx.Identity, formID uuid.UUID) error {
	return o.DB.UnfollowForm(ctx, db.UnfollowFormParams{FormID: formID, UserID: caller.Sub.ID})
}

func (o *Operations) ListFollowedForms(ctx context.Context, caller *idx.Identity) ([]uuid.UUID, error) {
	return o.DB.ListFollowedForms(ctx, caller.Sub.ID)
}
