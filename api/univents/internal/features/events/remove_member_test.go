package events_test

import (
	"context"
	"lib/database"
	"testing"
	"uuid"

	"github.com/ovechkin-dm/mockio/v2/mock"

	idx "sdk/identityx"
	"univents/internal/authz"
	events "univents/internal/features/events"
	"univents/models"
	"univents/ports"
)

func TestRemoveMember_StaffForbidden(t *testing.T) {
	ctrl := mock.NewMockController(t)

	var repo = mock.Mock[ports.EventRepo](ctrl)
	authzSvc := authz.New(repo)
	var txr = mock.Mock[database.TxRunner](ctrl)

	eventID := uuid.New()
	ownerID := uuid.New()
	staffID := uuid.New()

	cmd := events.New(events.Deps{
		Events: repo,
		Authz:  authzSvc,
		Badges: mock.Mock[ports.BadgeStaffOps](ctrl),
		Tx:     txr,
	})

	ctx := idx.WithIdentity(context.Background(), &idx.Identity{
		Sub: idx.Subject{ID: staffID},
	})

	event := &models.Event{
		ID:      eventID,
		OwnerID: ownerID,
	}

	mock.When(repo.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(event, nil)
	mock.When(repo.GetRole(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())).
		ThenReturn(models.EventMemberRoleStaff, nil)

	err := cmd.RemoveMember(ctx, eventID, models.RemoveMemberInput{
		Email: "someone@example.com",
	})
	if err == nil {
		t.Fatal("expected forbidden error, got nil")
	}
}

func TestRemoveMember_OwnerGetsPastAuth(t *testing.T) {
	ctrl := mock.NewMockController(t)

	var repo = mock.Mock[ports.EventRepo](ctrl)
	authzSvc := authz.New(repo)
	var txr = mock.Mock[database.TxRunner](ctrl)

	eventID := uuid.New()
	ownerID := uuid.New()

	cmd := events.New(events.Deps{
		Events: repo,
		Authz:  authzSvc,
		Badges: mock.Mock[ports.BadgeStaffOps](ctrl),
		Tx:     txr,
	})

	ctx := idx.WithIdentity(context.Background(), &idx.Identity{
		Sub: idx.Subject{ID: ownerID},
	})

	event := &models.Event{
		ID:      eventID,
		OwnerID: ownerID,
	}

	mock.When(repo.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(event, nil)
	mock.When(repo.GetRole(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())).
		ThenReturn(models.EventMemberRoleOwner, nil)

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on nil idx client, but didn't panic")
		}
	}()

	_ = cmd.RemoveMember(ctx, eventID, models.RemoveMemberInput{
		Email: "someone@example.com",
	})
}

func TestRemoveMember_NoIdentity(t *testing.T) {
	ctrl := mock.NewMockController(t)

	var repo = mock.Mock[ports.EventRepo](ctrl)
	authzSvc := authz.New(repo)
	var txr = mock.Mock[database.TxRunner](ctrl)

	cmd := events.New(events.Deps{
		Events: repo,
		Authz:  authzSvc,
		Badges: mock.Mock[ports.BadgeStaffOps](ctrl),
		Tx:     txr,
	})

	// The event loads before the access check finds no caller.
	mock.When(repo.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(&models.Event{ID: uuid.New()}, nil)

	err := cmd.RemoveMember(context.Background(), uuid.New(), models.RemoveMemberInput{
		Email: "someone@example.com",
	})
	if err == nil {
		t.Fatal("expected identity error, got nil")
	}
}
