package notifications_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/notifications"
	"IdentityX/internal/testsetup"
	"IdentityX/models"
)

func actorCtx(a *models.Actor) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: a.ID, Type: models.HumanActorType},
	})
}

func mustCreateNotification(t *testing.T, queries *db.DB, n db.CreateNotificationParams) *models.Notification {
	t.Helper()
	created, err := queries.CreateNotification(context.Background(), n)
	if err != nil {
		t.Fatalf("create notification: %v", err)
	}
	return created
}

func TestNotificationsCRUDAndFiltersRealDB(t *testing.T) {
	w := testsetup.New(t)
	ctx := context.Background()
	ops := notifications.New(notifications.Deps{DB: w.DB})

	emailA, emailB := new("notif-a@trieoh.com"), new("notif-b@trieoh.com")
	actorA, err := w.DB.RegisterActor(ctx, db.RegisterActorParams{AuthMethod: models.PasswordAuthMethod, Email: emailA, Type: models.HumanActorType})
	if err != nil {
		t.Fatalf("register actorA: %v", err)
	}
	actorB, err := w.DB.RegisterActor(ctx, db.RegisterActorParams{AuthMethod: models.PasswordAuthMethod, Email: emailB, Type: models.HumanActorType})
	if err != nil {
		t.Fatalf("register actorB: %v", err)
	}
	ctxA, ctxB := actorCtx(actorA), actorCtx(actorB)

	n1 := mustCreateNotification(t, w.DB, db.CreateNotificationParams{
		ActorID: actorA.ID, Kind: "org_invitation", Category: models.NotificationCategoryAction, Payload: json.RawMessage(`{"status":"pending"}`),
	})
	n2 := mustCreateNotification(t, w.DB, db.CreateNotificationParams{
		ActorID: actorA.ID, Kind: "invitation_accepted", Category: models.NotificationCategoryInfo, Payload: json.RawMessage(`{"ok":true}`),
	})
	_ = mustCreateNotification(t, w.DB, db.CreateNotificationParams{
		ActorID: actorA.ID, Kind: "org_invitation", Category: models.NotificationCategoryAction, Payload: json.RawMessage(`{"status":"pending"}`),
	})
	_ = mustCreateNotification(t, w.DB, db.CreateNotificationParams{
		ActorID: actorB.ID, Kind: "org_invitation", Category: models.NotificationCategoryAction, Payload: json.RawMessage(`{"status":"pending"}`),
	})

	t.Run("list, filter by kind, and paginate", func(t *testing.T) {
		assertNotificationListFilters(ctxA, t, ops, n2.ID)
	})
	t.Run("mark read, cross-actor 404, and read-all", func(t *testing.T) {
		assertNotificationReadTransitions(ctxA, ctxB, t, ops, n1.ID)
	})
}

func assertNotificationListFilters(ctxA context.Context, t *testing.T, ops *notifications.Operations, middleID uuid.UUID) {
	t.Helper()
	list, err := ops.ListMyNotifications(ctxA, testsetup.Caller(ctxA), models.ListNotificationsInput{})
	if err != nil || len(list.Items) != 3 || list.UnreadCount != 3 {
		t.Fatalf("want 3 items and 3 unread, got %+v (err=%v)", list, err)
	}

	kindFilter := new("org_invitation")
	byKind, err := ops.ListMyNotifications(ctxA, testsetup.Caller(ctxA), models.ListNotificationsInput{Kind: kindFilter})
	if err != nil || len(byKind.Items) != 2 || byKind.UnreadCount != 3 {
		t.Fatalf("want 2 org_invitation items and total unread 3, got %+v (err=%v)", byKind, err)
	}

	lim, off := new(1), new(1)
	paged, err := ops.ListMyNotifications(ctxA, testsetup.Caller(ctxA), models.ListNotificationsInput{Limit: lim, Offset: off})
	if err != nil || len(paged.Items) != 1 || paged.Items[0].ID != middleID {
		t.Fatalf("expected middle item %s, got %+v (err=%v)", middleID, paged, err)
	}
}

func assertNotificationReadTransitions(ctxA, ctxB context.Context, t *testing.T, ops *notifications.Operations, n1ID uuid.UUID) {
	t.Helper()
	_, err := ops.MarkNotificationRead(ctxB, testsetup.Caller(ctxB), n1ID)
	if !errors.Is(err, errs.ErrNotificationNotFound) {
		t.Fatalf("cross-actor mark read: want ErrNotificationNotFound, got %v", err)
	}

	marked, err := ops.MarkNotificationRead(ctxA, testsetup.Caller(ctxA), n1ID)
	if err != nil || marked.ReadAt == nil {
		t.Fatalf("mark n1 read: got %+v (err=%v)", marked, err)
	}

	unreadOnly := new(true)
	unreadList, err := ops.ListMyNotifications(ctxA, testsetup.Caller(ctxA), models.ListNotificationsInput{Unread: unreadOnly})
	if err != nil || len(unreadList.Items) != 2 || unreadList.UnreadCount != 2 {
		t.Fatalf("want 2 unread items, got %+v (err=%v)", unreadList, err)
	}

	err = ops.MarkAllNotificationsRead(ctxA, testsetup.Caller(ctxA))
	if err != nil {
		t.Fatalf("mark all read: %v", err)
	}
	afterAll, err := ops.ListMyNotifications(ctxA, testsetup.Caller(ctxA), models.ListNotificationsInput{Unread: unreadOnly})
	if err != nil || len(afterAll.Items) != 0 || afterAll.UnreadCount != 0 {
		t.Fatalf("want 0 unread after read-all, got %+v (err=%v)", afterAll, err)
	}

	listB, err := ops.ListMyNotifications(ctxB, testsetup.Caller(ctxB), models.ListNotificationsInput{})
	if err != nil || listB.UnreadCount != 1 {
		t.Fatalf("actor B should still have 1 unread, got %+v (err=%v)", listB, err)
	}
}
