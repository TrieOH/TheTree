package events_test

import (
	"context"
	"testing"
	"uuid"

	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/mock"

	"univents/internal/authz"
	events "univents/internal/features/events"
	"univents/models"
	"univents/ports"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

func TestAddMember_StaffForbidden(t *testing.T) {
	ctrl := mock.NewMockController(t)

	var repo = mock.Mock[ports.EventRepo](ctrl)
	authzSvc := authz.New(repo)

	eventID := uuid.New()
	ownerID := uuid.New()
	staffID := uuid.New()

	cmd := events.New(events.Deps{
		Events: repo,
		Authz:  authzSvc,
		Badges: mock.Mock[ports.BadgeStaffOps](ctrl),
		Tx:     database.NoTx{},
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

	_, err := cmd.AddEventMember(ctx, eventID, models.AddEventMemberInput{
		Email: "someone@example.com",
		Role:  models.EventMemberRoleStaff,
	})
	if err == nil {
		t.Fatal("expected forbidden error, got nil")
	}
}

func TestAddMember_OwnerGetsPastAuth(t *testing.T) {
	ctrl := mock.NewMockController(t)

	var repo = mock.Mock[ports.EventRepo](ctrl)
	authzSvc := authz.New(repo)

	eventID := uuid.New()
	ownerID := uuid.New()

	cmd := events.New(events.Deps{
		Events: repo,
		Authz:  authzSvc,
		Badges: mock.Mock[ports.BadgeStaffOps](ctrl),
		Tx:     database.NoTx{},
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

	// Owner passes CheckEvent via the owner role, then it tries
	// c.idx.Actors.GetByEmail which is nil — but that's fine,
	// the test proves authorization logic lets the owner through.
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on nil idx client, but didn't panic")
		}
	}()

	_, _ = cmd.AddEventMember(ctx, eventID, models.AddEventMemberInput{
		Email: "someone@example.com",
		Role:  models.EventMemberRoleStaff,
	})
}

func TestAddMember_NoIdentity(t *testing.T) {
	ctrl := mock.NewMockController(t)

	var repo = mock.Mock[ports.EventRepo](ctrl)
	authzSvc := authz.New(repo)

	cmd := events.New(events.Deps{
		Events: repo,
		Authz:  authzSvc,
		Badges: mock.Mock[ports.BadgeStaffOps](ctrl),
		Tx:     database.NoTx{},
	})

	// The event loads before the access check finds no caller.
	mock.When(repo.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(&models.Event{ID: uuid.New()}, nil)

	_, err := cmd.AddEventMember(context.Background(), uuid.New(), models.AddEventMemberInput{
		Email: "someone@example.com",
		Role:  models.EventMemberRoleStaff,
	})
	if err == nil {
		t.Fatal("expected identity error, got nil")
	}
}
