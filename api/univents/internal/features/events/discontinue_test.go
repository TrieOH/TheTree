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

func TestDiscontinue_OwnerCanDiscontinueActive(t *testing.T) {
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
		Status:  models.EventStatusActive,
	}

	mock.When(repo.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(event, nil)
	mock.When(repo.GetRole(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())).
		ThenReturn(models.EventMemberRoleOwner, nil)
	mock.When(repo.Discontinue(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)

	err := cmd.Discontinue(ctx, eventID)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	_ = mock.Verify(repo, mock.Once()).Discontinue(mock.AnyContext(), mock.Any[uuid.UUID]())
}

func TestDiscontinue_AdminCanDiscontinueActive(t *testing.T) {
	ctrl := mock.NewMockController(t)

	var repo = mock.Mock[ports.EventRepo](ctrl)
	authzSvc := authz.New(repo)
	var txr = mock.Mock[database.TxRunner](ctrl)

	eventID := uuid.New()
	ownerID := uuid.New()
	adminID := uuid.New()

	cmd := events.New(events.Deps{
		Events: repo,
		Authz:  authzSvc,
		Badges: mock.Mock[ports.BadgeStaffOps](ctrl),
		Tx:     txr,
	})

	ctx := idx.WithIdentity(context.Background(), &idx.Identity{
		Sub: idx.Subject{ID: adminID},
	})

	event := &models.Event{
		ID:      eventID,
		OwnerID: ownerID,
		Status:  models.EventStatusActive,
	}

	mock.When(repo.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(event, nil)
	mock.When(repo.GetRole(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())).
		ThenReturn(models.EventMemberRoleAdmin, nil)
	mock.When(repo.Discontinue(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)

	err := cmd.Discontinue(ctx, eventID)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	_ = mock.Verify(repo, mock.Once()).Discontinue(mock.AnyContext(), mock.Any[uuid.UUID]())
}

func TestDiscontinue_CannotDiscontinueNonActive(t *testing.T) {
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
		Status:  models.EventStatusDraft,
	}

	mock.When(repo.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(event, nil)

	err := cmd.Discontinue(ctx, eventID)
	if err == nil {
		t.Fatal("expected bad request error, got nil")
	}

	_ = mock.Verify(repo, mock.Never()).Discontinue(mock.AnyContext(), mock.Any[uuid.UUID]())
}

func TestDiscontinue_StaffForbidden(t *testing.T) {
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
		Status:  models.EventStatusActive,
	}

	mock.When(repo.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(event, nil)
	mock.When(repo.GetRole(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())).
		ThenReturn(models.EventMemberRoleStaff, nil)

	err := cmd.Discontinue(ctx, eventID)
	if err == nil {
		t.Fatal("expected forbidden error, got nil")
	}

	_ = mock.Verify(repo, mock.Never()).Discontinue(mock.AnyContext(), mock.Any[uuid.UUID]())
}

func TestDiscontinue_NoIdentity(t *testing.T) {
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

	err := cmd.Discontinue(context.Background(), uuid.New())
	if err == nil {
		t.Fatal("expected identity error, got nil")
	}
}
