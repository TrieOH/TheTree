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

	err := cmd.RemoveEventMember(ctx, eventID, uuid.New())
	if err == nil {
		t.Fatal("expected forbidden error, got nil")
	}
}

func TestRemoveMember_OwnerRemovesMember(t *testing.T) {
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

	memberID := uuid.New()
	err := cmd.RemoveEventMember(ctx, eventID, memberID)
	if err != nil {
		t.Fatalf("RemoveEventMember: %v", err)
	}
	_ = mock.Verify(repo, mock.Once()).RemoveEventMember(mock.AnyContext(), mock.Equal(eventID), mock.Equal(memberID))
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

	err := cmd.RemoveEventMember(context.Background(), uuid.New(), uuid.New())
	if err == nil {
		t.Fatal("expected identity error, got nil")
	}
}
