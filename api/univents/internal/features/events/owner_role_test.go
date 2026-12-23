package events_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/ovechkin-dm/mockio/v2/mock"

	"univents/errs"
	"univents/internal/authz"
	"univents/internal/features/checkouts"
	events "univents/internal/features/events"
	"univents/models"
	"univents/ports"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// ownerRoleEnv is an event whose caller holds callerRole and whose target
// (the actor every email resolves to) holds targetRole.
type ownerRoleEnv struct {
	repo     ports.EventRepo
	ops      *events.Operations
	ctx      context.Context
	event    *models.Event
	targetID uuid.UUID
}

func newOwnerRoleEnv(t *testing.T, callerRole, targetRole models.EventMemberRole, targetErr error) ownerRoleEnv {
	t.Helper()
	ctrl := mock.NewMockController(t)
	callerID, targetID := uuid.New(), uuid.New()
	event := &models.Event{ID: uuid.New(), OwnerID: uuid.New()}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(idx.Actor{ID: targetID})
	}))
	t.Cleanup(srv.Close)
	client, err := idx.NewClient(idx.Config{BaseURL: srv.URL, APIKey: "test", ProjectID: uuid.New()})
	if err != nil {
		t.Fatalf("idx client: %v", err)
	}

	repo := mock.Mock[ports.EventRepo](ctrl)
	mock.When(repo.GetByID(mock.AnyContext(), mock.Equal(event.ID))).ThenReturn(event, nil)
	mock.When(repo.GetRole(mock.AnyContext(), mock.Equal(callerID), mock.Equal(event.ID))).ThenReturn(callerRole, nil)
	mock.When(repo.GetRole(mock.AnyContext(), mock.Equal(targetID), mock.Equal(event.ID))).ThenReturn(targetRole, targetErr)
	mock.When(repo.AddEventMember(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID](), mock.Any[models.EventMemberRole]())).
		ThenReturn(&models.EventMember{UserID: targetID}, nil)

	return ownerRoleEnv{
		repo: repo,
		ops: events.New(events.Deps{
			Events: repo, Actors: checkouts.NewSDKActorResolver(client.Actors), Authz: authz.New(repo),
			Badges: mock.Mock[ports.BadgeStaffOps](ctrl), Tx: database.NoTx{},
		}),
		ctx:      idx.WithIdentity(context.Background(), &idx.Identity{Sub: idx.Subject{ID: callerID}}),
		event:    event,
		targetID: targetID,
	}
}

func TestAddMember_OnlyOwnerGrantsOwner(t *testing.T) {
	cases := []struct {
		name         string
		caller, role models.EventMemberRole
		want         error
	}{
		{"admin grants owner", models.EventMemberRoleAdmin, models.EventMemberRoleOwner, libauthz.ErrInsufficientRole},
		{"admin grants admin", models.EventMemberRoleAdmin, models.EventMemberRoleAdmin, nil},
		{"owner grants owner", models.EventMemberRoleOwner, models.EventMemberRoleOwner, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newOwnerRoleEnv(t, tc.caller, "", database.ErrNotFound)
			_, err := e.ops.AddEventMember(e.ctx, e.event.ID, models.AddEventMemberInput{Email: "x@example.com", Role: tc.role})
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRemoveMember_OwnerGuards(t *testing.T) {
	cases := []struct {
		name           string
		caller, target models.EventMemberRole
		targetErr      error
		isEventOwner   bool
		want           error
	}{
		{name: "admin removes staff", caller: models.EventMemberRoleAdmin, target: models.EventMemberRoleStaff},
		{name: "admin removes a non-member", caller: models.EventMemberRoleAdmin, targetErr: database.ErrNotFound},
		{name: "admin removes a co-owner", caller: models.EventMemberRoleAdmin, target: models.EventMemberRoleOwner, want: libauthz.ErrInsufficientRole},
		{name: "owner removes a co-owner", caller: models.EventMemberRoleOwner, target: models.EventMemberRoleOwner},
		{name: "admin removes the event owner", caller: models.EventMemberRoleAdmin, target: models.EventMemberRoleOwner, isEventOwner: true, want: errs.ErrRemoveEventOwner},
		{name: "co-owner removes the event owner", caller: models.EventMemberRoleOwner, target: models.EventMemberRoleOwner, isEventOwner: true, want: errs.ErrRemoveEventOwner},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newOwnerRoleEnv(t, tc.caller, tc.target, tc.targetErr)
			if tc.isEventOwner {
				e.event.OwnerID = e.targetID
			}
			err := e.ops.RemoveEventMember(e.ctx, e.event.ID, e.targetID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				_ = mock.Verify(e.repo, mock.Never()).RemoveEventMember(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())
			} else {
				_ = mock.Verify(e.repo, mock.Once()).RemoveEventMember(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())
			}
		})
	}
}
