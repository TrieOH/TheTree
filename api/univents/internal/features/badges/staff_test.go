package badges_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"univents/internal/testsetup"
	"univents/models"
)

// editions are a past, a current, a future and a draft edition of an event.
func editions(w *testsetup.World, event *models.Event) (past, current, future, draft *models.Edition) {
	return w.Edition(event, testsetup.Ending(time.Now().Add(-time.Hour))),
		w.Edition(event, testsetup.Ending(time.Now().Add(23*time.Hour))),
		w.Edition(event, testsetup.Ending(time.Now().Add(72*time.Hour))),
		w.Draft(event, testsetup.Ending(time.Now().Add(240*time.Hour)))
}

// staffStatus is the status of a user's staff badge of an edition, "" when
// they have none.
func staffStatus(w *testsetup.World, edition *models.Edition, userID uuid.UUID) string {
	return testsetup.Read[string](w, `SELECT coalesce((
		SELECT status FROM badge_emissions WHERE edition_id = $1 AND user_id = $2 AND origin = 'staff'), '')`, edition.ID, userID)
}

func TestAwardStaffBadgesForUser_OnlyPublishedCurrentOrFuture(t *testing.T) {
	w := testsetup.New(t)
	event := w.Event()
	userID := uuid.New()
	past, current, future, draft := editions(w, event)

	err := w.Badges.AwardStaffBadgesForUser(context.Background(), event.ID, userID)
	if err != nil {
		t.Fatalf("AwardStaffBadgesForUser: %v", err)
	}
	for _, ed := range []*models.Edition{current, future} {
		if got := staffStatus(w, ed, userID); got != "active" {
			t.Errorf("badge of the edition ending %s = %q, want active", ed.EndsAt, got)
		}
	}
	for _, ed := range []*models.Edition{past, draft} {
		if got := staffStatus(w, ed, userID); got != "" {
			t.Errorf("badge of the edition ending %s (draft: %v) = %q, want none", ed.EndsAt, ed.IsDraft, got)
		}
	}
}

func TestRevokeStaffBadgesForUser_KeepsPast(t *testing.T) {
	w := testsetup.New(t)
	event := w.Event()
	userID := uuid.New()
	past, current, _, _ := editions(w, event)
	staffBadge(t, w, past, userID)
	staffBadge(t, w, current, userID)

	err := w.Badges.RevokeStaffBadgesForUser(context.Background(), event.ID, userID)
	if err != nil {
		t.Fatalf("RevokeStaffBadgesForUser: %v", err)
	}
	if got := staffStatus(w, current, userID); got != "revoked" {
		t.Errorf("current edition badge = %q, want revoked", got)
	}
	if got := staffStatus(w, past, userID); got != "active" {
		t.Errorf("past edition badge = %q, want it kept (keepsake)", got)
	}
}

func TestAwardStaffBadgesForEdition_AllMembers(t *testing.T) {
	w := testsetup.New(t)
	event := w.Event()
	edition := w.Edition(event)
	staff := uuid.New()
	w.Member(event, staff, models.EventMemberRoleStaff)

	err := w.Badges.AwardStaffBadgesForEdition(context.Background(), edition.ID)
	if err != nil {
		t.Fatalf("AwardStaffBadgesForEdition: %v", err)
	}
	for _, member := range []uuid.UUID{event.OwnerID, staff} {
		if got := staffStatus(w, edition, member); got != "active" {
			t.Errorf("badge of member %s = %q, want active", member, got)
		}
	}
}
