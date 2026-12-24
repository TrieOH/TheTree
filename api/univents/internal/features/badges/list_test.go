package badges_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"univents/internal/sqlc"
	"univents/internal/testseed"
	"univents/models"
)

// listed is a user's public badges.
func listed(t *testing.T, w *testseed.World, userID uuid.UUID) *models.BadgeProfileGroups {
	t.Helper()
	groups, err := w.Badges.ListUserBadges(context.Background(), userID)
	if err != nil {
		t.Fatalf("ListUserBadges: %v", err)
	}
	return groups
}

func names(badges []models.BadgeProfileBadge) []string {
	out := make([]string, len(badges))
	for i, b := range badges {
		out[i] = b.EditionName
	}
	return out
}

func TestListUserBadges_GroupsAndSorts(t *testing.T) {
	w := testseed.New(t)
	userID := uuid.New()
	edition := func(name string, endsIn time.Duration) *models.Edition {
		ed := w.Edition(w.Event(), testseed.Ending(time.Now().Add(endsIn)), func(in *sqlc.CreateEditionParams) { in.EditionName = name })
		ticketBadge(t, w, w.Ticket(ed, 1000, nil), userID)
		return ed
	}
	current := edition("Current", 48*time.Hour)
	edition("Soon", 24*time.Hour)
	edition("Past", -48*time.Hour)
	edition("Long past", -480*time.Hour)
	staffBadge(t, w, current, userID)

	groups := listed(t, w, userID)
	// Current sorts soonest-ending first ("most current"), past latest first.
	if got := names(groups.Attendant.Current); len(got) != 2 || got[0] != "Soon" || got[1] != "Current" {
		t.Errorf("current attendant badges = %v, want [Soon Current]", got)
	}
	if got := names(groups.Attendant.Past); len(got) != 2 || got[0] != "Past" || got[1] != "Long past" {
		t.Errorf("past attendant badges = %v, want [Past Long past]", got)
	}
	if got := names(groups.Staff.Current); len(got) != 1 || got[0] != "Current" {
		t.Errorf("current staff badges = %v, want [Current]", got)
	}
}

// TestListUserBadges_DerivesTemplate pins which design a badge gets: staff
// gets the staff one and never leaks it to attendants, a ticket type's own
// wins over the edition's default, and without a match there is none.
func TestListUserBadges_DerivesTemplate(t *testing.T) {
	w := testseed.New(t)
	edition := w.Edition(w.Event())
	vip, basic := w.Ticket(edition, 9000, nil), w.Ticket(edition, 1000, nil)
	vipUser, basicUser, staffUser := uuid.New(), uuid.New(), uuid.New()
	ticketBadge(t, w, vip, vipUser)
	ticketBadge(t, w, basic, basicUser)
	staffBadge(t, w, edition, staffUser)

	check := func(wantVIP, wantBasic, wantStaff *models.BadgeTemplate) {
		t.Helper()
		wantTemplate(t, listed(t, w, vipUser).Attendant.Current[0].TemplateID, wantVIP)
		wantTemplate(t, listed(t, w, basicUser).Attendant.Current[0].TemplateID, wantBasic)
		wantTemplate(t, listed(t, w, staffUser).Staff.Current[0].TemplateID, wantStaff)
	}
	check(nil, nil, nil)
	byDefault := template(t, w, edition, "Default")
	check(byDefault, byDefault, byDefault)
	specific := template(t, w, edition, "VIP", forTicket(vip))
	check(specific, byDefault, byDefault)
	staff := template(t, w, edition, "Staff", forStaff)
	check(specific, byDefault, staff)

	got := listed(t, w, vipUser).Attendant.Current[0]
	if got.TicketName == nil || *got.TicketName != vip.Name || got.TemplateName == nil || *got.TemplateName != "VIP" || string(got.DesignData) != `{"bg": "#fff"}` {
		t.Errorf("badge = %+v, want its ticket's name and its template's name and design", got)
	}
	if want := testseed.AppURL + "/profile/" + vipUser.String(); got.ActionURL != want {
		t.Errorf("action_url = %q, want %q", got.ActionURL, want)
	}
}

// TestListUserBadges_ClaimsGiftAndEmitsDeferredBadge pins the profile-badges
// gift claim: a confirmed email-only gift (attendee_user_id NULL, badge
// deferred at approval) is claimed from the account's own email when the
// recipient's profile loads, and the deferred badge is emitted into the
// response. The account email casing differs from the gift email to exercise
// the normalization, mirroring the my-ticket claim.
func TestListUserBadges_ClaimsGiftAndEmitsDeferredBadge(t *testing.T) {
	w := testseed.New(t)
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
	if got := testseed.Read[uuid.UUID](w, "SELECT attendee_user_id FROM registrations WHERE id = $1", gift.ID); got != userID {
		t.Errorf("gift claimed by %s, want %s", got, userID)
	}
}

// TestListUserBadges_ClaimsPendingGiftWithoutEmitting pins that a pending
// gift is claimed (tied to the account) but emits no badge — emission waits
// for confirmation.
func TestListUserBadges_ClaimsPendingGiftWithoutEmitting(t *testing.T) {
	w := testseed.New(t)
	w.Gift(w.Ticket(w.Edition(w.Event()), 1000, nil), "sophia@example.com", models.RegistrationStatusPending)
	userID := uuid.New()
	w.Account("sophia@example.com", userID)

	if groups := listed(t, w, userID); len(groups.Attendant.Current)+len(groups.Attendant.Past) != 0 {
		t.Fatalf("pending gift must not render a badge, got %+v", groups.Attendant)
	}
	if got := testseed.Read[uuid.UUID](w, "SELECT attendee_user_id FROM registrations"); got != userID {
		t.Errorf("gift claimed by %s, want %s", got, userID)
	}
}

// TestListUserBadges_UnverifiedAccountClaimsNothing pins that an account that
// never proved it owns its email can't take the gifts sent to that address.
func TestListUserBadges_UnverifiedAccountClaimsNothing(t *testing.T) {
	w := testseed.New(t)
	w.Gift(w.Ticket(w.Edition(w.Event()), 1000, nil), "victim@example.com", models.RegistrationStatusConfirmed)
	userID := uuid.New()
	w.UnverifiedAccount("victim@example.com", userID)

	if groups := listed(t, w, userID); len(groups.Attendant.Current) != 0 {
		t.Fatalf("badges = %+v, want none", groups.Attendant)
	}
	if testseed.Read[bool](w, "SELECT attendee_user_id IS NOT NULL FROM registrations") {
		t.Error("the gift was claimed")
	}
}

// ── An edition's badges ──────────────────────────────────────────────────

func TestListEditionBadgeEmissions_IncludesAllStatuses(t *testing.T) {
	w := testseed.New(t)
	event := w.Event()
	edition := w.Edition(event)
	active := ticketBadge(t, w, w.Ticket(edition, 1000, nil), uuid.New())
	revoked := staffBadge(t, w, edition, uuid.New())
	w.Exec("UPDATE badge_emissions SET status = 'revoked', status_reason = 'staff removed' WHERE id = $1", revoked.ID)
	tpl := template(t, w, edition, "Default")

	items, err := w.Badges.ListEditionBadgeEmissions(testseed.As(event.OwnerID), edition.ID)
	if err != nil {
		t.Fatalf("ListEditionBadgeEmissions: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("want 2 items (active + revoked), got %d", len(items))
	}
	byID := map[uuid.UUID]models.BadgeEditionEmission{items[0].ID: items[0], items[1].ID: items[1]}
	if got := byID[revoked.ID]; got.Status != models.BadgeEmissionStatusRevoked || got.StatusReason == nil || *got.StatusReason != "staff removed" {
		t.Errorf("revoked emission = %+v, want it browsable, with its reason", got)
	}
	wantTemplate(t, byID[active.ID].TemplateID, tpl)

	_, err = w.Badges.ListEditionBadgeEmissions(testseed.As(uuid.New()), edition.ID)
	if err == nil {
		t.Error("a stranger can browse the badges")
	}
}

func TestGetEditionBadgesPrint(t *testing.T) {
	w := testseed.New(t)
	event := w.Event()
	edition := w.Edition(event)
	active := ticketBadge(t, w, w.Ticket(edition, 1000, nil), uuid.New())
	staff := staffBadge(t, w, edition, uuid.New())
	revoked := staffBadge(t, w, edition, uuid.New())
	w.Exec("UPDATE badge_emissions SET status = 'revoked' WHERE id = $1", revoked.ID)
	staffTemplate := template(t, w, edition, "Staff", forStaff)

	printed := func(ids *[]uuid.UUID) map[uuid.UUID]models.BadgePrintItem {
		t.Helper()
		items, err := w.Badges.GetEditionBadgesPrint(testseed.As(event.OwnerID), edition.ID, ids)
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
