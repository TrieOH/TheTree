package badges_test

import (
	"context"
	"testing"
	"uuid"

	"univents/internal/testsetup"
	"univents/models"
)

// listed is a user's public badges.
func listed(t *testing.T, w *testsetup.World, userID uuid.UUID) *models.BadgeProfileGroups {
	t.Helper()
	groups, err := w.Badges.ListUserBadges(context.Background(), userID)
	if err != nil {
		t.Fatalf("ListUserBadges: %v", err)
	}
	return groups
}

// TestListUserBadges_ClaimsGiftAndEmitsDeferredBadge pins the profile-badges
// gift claim: a confirmed email-only gift (attendee_user_id NULL, badge
// deferred at approval) is claimed from the account's own email when the
// recipient's profile loads, and the deferred badge is emitted into the
// response. The account email casing differs from the gift email to exercise
// the normalization, mirroring the my-ticket claim.
func TestListUserBadges_ClaimsGiftAndEmitsDeferredBadge(t *testing.T) {
	w := testsetup.New(t)
	gift := w.Gift(w.Ticket(w.Edition(w.Event()), 1000, nil), "sophia@example.com", models.RegistrationStatusConfirmed)
	userID := uuid.New()
	w.Account(" Sophia@Example.com ", userID)

	for range 2 { // the second read finds the badge, and claims nothing
		badges := listed(t, w, userID).Attendant.Current
		if len(badges) != 1 || badges[0].TicketName == nil || *badges[0].TicketName != "Standard" {
			t.Fatalf("badges = %+v, want the gifted ticket's", badges)
		}
	}
	if n := emissions(w); n != 1 {
		t.Errorf("emissions = %d, want 1", n)
	}
	if got := testsetup.Read[uuid.UUID](w, "SELECT attendee_user_id FROM registrations WHERE id = $1", gift.ID); got != userID {
		t.Errorf("gift claimed by %s, want %s", got, userID)
	}
}

// TestListUserBadges_ClaimsPendingGiftWithoutEmitting pins that a pending
// gift is claimed (tied to the account) but emits no badge — emission waits
// for confirmation.
func TestListUserBadges_ClaimsPendingGiftWithoutEmitting(t *testing.T) {
	w := testsetup.New(t)
	w.Gift(w.Ticket(w.Edition(w.Event()), 1000, nil), "sophia@example.com", models.RegistrationStatusPending)
	userID := uuid.New()
	w.Account("sophia@example.com", userID)

	if groups := listed(t, w, userID); len(groups.Attendant.Current)+len(groups.Attendant.Past) != 0 {
		t.Fatalf("pending gift must not render a badge, got %+v", groups.Attendant)
	}
	if got := testsetup.Read[uuid.UUID](w, "SELECT attendee_user_id FROM registrations"); got != userID {
		t.Errorf("gift claimed by %s, want %s", got, userID)
	}
}

// TestListUserBadges_UnverifiedAccountClaimsNothing pins that an account that
// never proved it owns its email can't take the gifts sent to that address.
func TestListUserBadges_UnverifiedAccountClaimsNothing(t *testing.T) {
	w := testsetup.New(t)
	w.Gift(w.Ticket(w.Edition(w.Event()), 1000, nil), "victim@example.com", models.RegistrationStatusConfirmed)
	userID := uuid.New()
	w.UnverifiedAccount("victim@example.com", userID)

	if groups := listed(t, w, userID); len(groups.Attendant.Current) != 0 {
		t.Fatalf("badges = %+v, want none", groups.Attendant)
	}
	if testsetup.Read[bool](w, "SELECT attendee_user_id IS NOT NULL FROM registrations") {
		t.Error("the gift was claimed")
	}
}

// ── An edition's badges ──────────────────────────────────────────────────

func TestGetEditionBadgesPrint(t *testing.T) {
	w := testsetup.New(t)
	event := w.Event()
	edition := w.Edition(event)
	active := ticketBadge(t, w, w.Ticket(edition, 1000, nil), uuid.New())
	staff := staffBadge(t, w, edition, uuid.New())
	revoked := staffBadge(t, w, edition, uuid.New())
	w.Exec("UPDATE badge_emissions SET status = 'revoked' WHERE id = $1", revoked.ID)
	staffTemplate := template(t, w, edition, "Staff", forStaff)

	printed := func(ids *[]uuid.UUID) map[uuid.UUID]models.BadgePrintItem {
		t.Helper()
		items, err := w.Badges.GetEditionBadgesPrint(testsetup.As(event.OwnerID), edition.ID, ids)
		if err != nil {
			t.Fatalf("GetEditionBadgesPrint: %v", err)
		}
		out := map[uuid.UUID]models.BadgePrintItem{}
		for _, item := range items {
			out[item.EmissionID] = item
			if len(item.DesignData) != 0 {
				t.Errorf("design_data should be omitted from the print payload (fetched via templates), got %s", item.DesignData)
			}
		}
		return out
	}

	// Revoked badges must not print.
	all := printed(nil)
	if len(all) != 2 {
		t.Fatalf("printed %+v, want the two active ones", all)
	}
	wantTemplate(t, all[active.ID].TemplateID, nil)
	wantTemplate(t, all[staff.ID].TemplateID, staffTemplate)
	if got := all[active.ID]; got.ActionURL == "" || got.EditionName != edition.Name || got.EventName != event.FullName {
		t.Errorf("want resolved variables, got %+v", got)
	}
	if got := printed(&[]uuid.UUID{}); len(got) != 2 {
		t.Errorf("printed %+v for no ids, want all the active ones", got)
	}

	only := printed(&[]uuid.UUID{staff.ID, revoked.ID})
	if _, ok := only[staff.ID]; len(only) != 1 || !ok {
		t.Errorf("printed %+v, want only %s", only, staff.ID)
	}
}
