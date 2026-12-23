package events_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/mock"

	"univents/errs"
	"univents/internal/authz"
	"univents/internal/features/checkouts"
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

// An owner gets past the access check, and an email without an account is
// told apart from a failed lookup.
func TestAddMember_NoAccount(t *testing.T) {
	ctrl := mock.NewMockController(t)

	var repo = mock.Mock[ports.EventRepo](ctrl)
	authzSvc := authz.New(repo)

	eventID := uuid.New()
	ownerID := uuid.New()

	// IdentityX's answer for an email it doesn't know.
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	client, err := idx.NewClient(idx.Config{BaseURL: srv.URL, APIKey: "test", ProjectID: uuid.New()})
	if err != nil {
		t.Fatalf("idx client: %v", err)
	}

	cmd := events.New(events.Deps{
		Events: repo,
		Actors: checkouts.NewSDKActorResolver(client.Actors),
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

	_, err = cmd.AddEventMember(ctx, eventID, models.AddEventMemberInput{
		Email: "someone@example.com",
		Role:  models.EventMemberRoleStaff,
	})
	if !errors.Is(err, errs.ErrMemberAccountNotFound) {
		t.Fatalf("err = %v, want ErrMemberAccountNotFound", err)
	}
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
