package events_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"univents/gen/errs"
	events "univents/internal/features/events"
	"univents/internal/testsetup"
	"univents/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

func newOps(w *testsetup.World) *events.Operations {
	return events.New(events.Deps{DB: w.DB, Accounts: w.Accounts, Badges: w.Badges, Authz: w.Authz})
}

// member is a new member of event, signed in; an owner here is a co-owner.
func member(w *testsetup.World, event *models.Event, role models.EventMemberRole) (context.Context, uuid.UUID) {
	id := uuid.New()
	w.Member(event, id, role)
	return testsetup.As(id), id
}

// roleOf is a user's role in event, "" when they aren't a member.
func roleOf(w *testsetup.World, event *models.Event, userID uuid.UUID) string {
	return testsetup.Read[string](w, "SELECT coalesce((SELECT role FROM event_members WHERE event_id = $1 AND user_id = $2 AND deleted_at IS NULL), '')", event.ID, userID)
}

// ── Events ───────────────────────────────────────────────────────────────

func TestCreateEvent(t *testing.T) {
	w := testsetup.New(t)
	ownerID := uuid.New()

	event, err := newOps(w).CreateEvent(context.Background(), testsetup.Person(ownerID), models.CreateEventInput{FullName: "Test Event", Slug: "test-event"})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	if event.OwnerID != ownerID || event.Slug != "test-event" || event.Status != models.EventStatusDraft {
		t.Fatalf("event = %+v, want a draft owned by the caller", event)
	}
	if got := roleOf(w, event, ownerID); got != "owner" {
		t.Fatalf("the creator's role = %q, want owner", got)
	}
}

// TestCreateEvent_AllOrNothing pins the transaction: an event whose owner
// can't be added as a member isn't created.
func TestCreateEvent_AllOrNothing(t *testing.T) {
	first := testsetup.New(t)
	boom := errors.New("connection lost")
	w := first.Hook(func(sql string) error {
		if testsetup.IsQuery(sql, "AddEventMember") {
			return boom
		}
		return nil
	})

	_, err := newOps(w).CreateEvent(context.Background(), testsetup.Person(uuid.New()), models.CreateEventInput{FullName: "Test Event", Slug: "test-event"})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if n := testsetup.Read[int64](first, "SELECT count(*) FROM events"); n != 0 {
		t.Fatalf("events = %d, want 0", n)
	}
}

// ── Members ──────────────────────────────────────────────────────────────

// TestAddEventMember pins who adds whom: admins add members, and only an
// owner makes another one.
func TestAddEventMember(t *testing.T) {
	for name, tc := range map[string]struct {
		caller, role models.EventMemberRole
		want         error
	}{
		"staff adds staff":   {models.EventMemberRoleStaff, models.EventMemberRoleStaff, libauthz.ErrInsufficientRole},
		"admin grants owner": {models.EventMemberRoleAdmin, models.EventMemberRoleOwner, libauthz.ErrInsufficientRole},
		"admin grants admin": {models.EventMemberRoleAdmin, models.EventMemberRoleAdmin, nil},
		"owner grants owner": {models.EventMemberRoleOwner, models.EventMemberRoleOwner, nil},
	} {
		t.Run(name, func(t *testing.T) {
			w := testsetup.New(t)
			event := w.Event()
			edition := w.Edition(event)
			ctx, _ := member(w, event, tc.caller)
			targetID := uuid.New()
			w.Account("someone@example.com", targetID)

			_, err := newOps(w).AddEventMember(ctx, event.ID, models.AddEventMemberInput{Email: "someone@example.com", Role: tc.role})
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			wantRole, wantBadges := string(tc.role), int64(1)
			if tc.want != nil {
				wantRole, wantBadges = "", 0
			}
			if got := roleOf(w, event, targetID); got != wantRole {
				t.Errorf("role = %q, want %q", got, wantRole)
			}
			badges := testsetup.Read[int64](w, "SELECT count(*) FROM badge_emissions WHERE user_id = $1 AND edition_id = $2 AND origin = 'staff'", targetID, edition.ID)
			if badges != wantBadges {
				t.Errorf("staff badges = %d, want %d", badges, wantBadges)
			}
		})
	}
}

func TestRemoveEventMember(t *testing.T) {
	const theEventOwner, nobody = models.EventMemberRole("the event's owner"), models.EventMemberRole("")
	for name, tc := range map[string]struct {
		caller, target models.EventMemberRole
		want           error
	}{
		"staff removes staff":              {models.EventMemberRoleStaff, models.EventMemberRoleStaff, libauthz.ErrInsufficientRole},
		"admin removes staff":              {models.EventMemberRoleAdmin, models.EventMemberRoleStaff, nil},
		"owner removes staff":              {models.EventMemberRoleOwner, models.EventMemberRoleStaff, nil},
		"admin removes a non-member":       {models.EventMemberRoleAdmin, nobody, nil},
		"admin removes a co-owner":         {models.EventMemberRoleAdmin, models.EventMemberRoleOwner, libauthz.ErrInsufficientRole},
		"owner removes a co-owner":         {models.EventMemberRoleOwner, models.EventMemberRoleOwner, nil},
		"admin removes the event owner":    {models.EventMemberRoleAdmin, theEventOwner, errs.ErrRemoveEventOwner},
		"co-owner removes the event owner": {models.EventMemberRoleOwner, theEventOwner, errs.ErrRemoveEventOwner},
	} {
		t.Run(name, func(t *testing.T) {
			w := testsetup.New(t)
			event := w.Event()
			ctx, _ := member(w, event, tc.caller)
			targetID := event.OwnerID
			switch tc.target { //nolint:exhaustive // the rest are plain members
			case theEventOwner:
			case nobody:
				targetID = uuid.New()
			default:
				_, targetID = member(w, event, tc.target)
			}
			before := roleOf(w, event, targetID)

			err := newOps(w).RemoveEventMember(ctx, event.ID, targetID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			want := ""
			if tc.want != nil {
				want = before
			}
			if got := roleOf(w, event, targetID); got != want {
				t.Fatalf("role after = %q, want %q", got, want)
			}
		})
	}
}
