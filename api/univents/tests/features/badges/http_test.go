package badges_test

import (
	"net/http"
	"testing"
	"time"
	"uuid"

	"univents/internal/testsetup/api"
	"univents/models"

	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

// queued are the badge emails waiting to go out since last asked.
func queued(f *api.API) []models.BadgeEmail {
	f.T.Helper()
	return jobstest.Args[models.BadgeEmail](f.T, f.Jobs.Take(), "badges.send_email")
}

// profile is what anybody sees on somebody's profile.
func profile(f *api.API, who *api.Person) models.BadgeProfileGroups {
	f.T.Helper()
	return f.Call(http.MethodGet, api.Path("users", who.ID, "/badges"), nil).Read[models.BadgeProfileGroups](http.StatusOK)
}

// ── for a ticket ──────────────────────────────────────────────────────────

func TestATicketsBadgeIsEmailedOnce(t *testing.T) {
	f := api.New(t)
	s := f.Store()
	ana := f.Attendee(s.Edition, f.Ticket(s.Owner, s.Edition, 0, nil))
	emails := queued(f)
	if len(emails) != 1 {
		t.Fatalf("%d emails to send, want 1", len(emails))
	}
	for range 2 {
		f.RunJob("badges.send_email", emails[0])
	}
	if email := f.Mail.One(t); !email.IsTo(ana.Email) {
		t.Errorf("sent to %v", email.To)
	}
	if n := f.Database.Count(t, `badge_emissions WHERE id = $1 AND registration_id = $2 AND user_id = $3 AND origin = 'participant' AND email_sent_at IS NOT NULL`,
		emails[0].EmissionID, emails[0].RegistrationID, ana.ID); n != 1 {
		t.Error("the badge isn't ana's, or isn't marked as sent")
	}
}

// Whoever gets a second ticket, after a refund, has the same badge, for the new
// ticket, and hears of it again.
func TestTheBadgeOfASecondTicket(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	free := f.Ticket(s.Owner, s.Edition, 0, nil)
	f.Buy(ana, s.Edition, api.ForTicket(free, ana.Email))
	first := queued(f)[0]
	f.RunJob("badges.send_email", first)
	f.Mail.Clean(t)
	f.Exec(`UPDATE registrations SET status = 'cancelled'`)
	f.Exec(`UPDATE badge_emissions SET status = 'revoked', status_reason = 'refunded'`)

	f.Buy(ana, s.Edition, api.ForTicket(free, ana.Email))
	second := queued(f)[0]
	if second.EmissionID != first.EmissionID || second.RegistrationID == first.RegistrationID {
		t.Errorf("the badges are %+v and %+v, want one badge and two tickets", first, second)
	}
	if n := f.Database.Count(t, `badge_emissions WHERE status = 'active' AND registration_id = $1`, second.RegistrationID); n != 1 {
		t.Error("the badge isn't back, for the second ticket")
	}
	f.RunJob("badges.send_email", second)
	f.Mail.One(t)
}

// ── on a profile ──────────────────────────────────────────────────────────

// Opening a profile claims the gifts its person got before having an account, if
// they proved the address. A gift nobody paid for has no badge yet.
func TestAProfileClaimsItsGifts(t *testing.T) {
	f := api.New(t)
	s := f.Store()
	f.Paid(f.Buy(f.Person(), s.Edition, api.ForTicket(s.Ticket, "paid@example.com"), api.ForTicket(s.Ticket, "squatter@example.com")).PurchaseID)
	f.Buy(f.Person(), s.Edition, api.ForTicket(s.Ticket, "unpaid@example.com"))
	paid, unpaid, squatter := f.PersonAt("paid@example.com"), f.PersonAt("unpaid@example.com"), f.PersonAt("squatter@example.com")
	squatter.Unverify()

	for range 2 { // the second time there's nothing to claim
		if got := profile(f, paid).Attendant.Current; len(got) != 1 || got[0].TicketName == nil || *got[0].TicketName != s.Ticket.Name {
			t.Errorf("paid has %+v, want the ticket's", got)
		}
	}
	for _, who := range []*api.Person{unpaid, squatter} {
		if got := profile(f, who).Attendant; len(got.Current)+len(got.Past) != 0 {
			t.Errorf("%s has %+v, want none", who.Email, got)
		}
	}
	for who, want := range map[*api.Person]int{paid: 1, unpaid: 1, squatter: 0} {
		if n := f.Database.Count(t, `registrations WHERE attendee_user_id = $1`, who.ID); n != want {
			t.Errorf("%s claimed %d, want %d", who.Email, n, want)
		}
	}
}

// ── for the staff ─────────────────────────────────────────────────────────

// Publishing an edition gives a badge to everybody in the team. Joining gives the
// ones of the published editions that aren't over, and leaving takes those back.
func TestStaffBadges(t *testing.T) {
	f := api.New(t)
	owner, ana := f.Person(), f.Person()
	event := f.Event(owner)
	past, soon, later := f.EditionEnding(owner, event, -time.Hour), f.Edition(owner, event), f.EditionEnding(owner, event, 72*time.Hour)
	draft := f.Draft(owner, event, 240*time.Hour)
	want := func(when string, who *api.Person, badges map[*models.Edition]string) {
		t.Helper()
		for name, edition := range map[string]*models.Edition{"past": past, "soon": soon, "later": later, "draft": draft} {
			got := f.Database.All[string](t, `SELECT status FROM badge_emissions WHERE edition_id = $1 AND user_id = $2 AND origin = 'staff'`, edition.ID, who.ID)
			if status := badges[edition]; status == "" && len(got) != 0 || status != "" && (len(got) != 1 || got[0] != status) {
				t.Errorf("%s, the badge of the %s edition is %v, want %q", when, name, got, status)
			}
		}
	}
	f.Join(event, owner, ana, models.EventMemberRoleStaff)
	want("joining", ana, map[*models.Edition]string{soon: "active", later: "active"})

	owner.Call(http.MethodPost, api.Path("editions", draft.ID, "/publish"), nil).Is(http.StatusNoContent)
	want("publishing", ana, map[*models.Edition]string{soon: "active", later: "active", draft: "active"})
	want("publishing", owner, map[*models.Edition]string{past: "active", soon: "active", later: "active", draft: "active"})

	f.Exec(`UPDATE editions SET ends_at = now() - interval '1 minute' WHERE id = $1`, soon.ID)
	owner.Call(http.MethodDelete, api.Path("events", event.ID, "/members/"+ana.ID.String()), nil).Is(http.StatusNoContent)
	want("leaving", ana, map[*models.Edition]string{soon: "active", later: "revoked", draft: "revoked"})
}

// ── to print ──────────────────────────────────────────────────────────────

// The organizer prints the badges that are valid, each with its template.
func TestPrintingBadges(t *testing.T) {
	f := api.New(t)
	s, staff := f.Store(), f.Person()
	ana := f.Attendee(s.Edition, f.Ticket(s.Owner, s.Edition, 0, nil))
	f.Join(s.Event, s.Owner, staff, models.EventMemberRoleStaff)
	f.Exec(`UPDATE badge_emissions SET status = 'revoked' WHERE user_id = $1`, s.Owner.ID)
	template := s.Owner.Call(http.MethodPost, api.Path("editions", s.Edition.ID, "/badges"), api.Object{
		"name": "Staff", "origin": "staff", "design_data": api.Object{"bg": "#fff"},
	}).ID()
	badge := func(who *api.Person) uuid.UUID {
		return f.Database.One[uuid.UUID](t, `SELECT id FROM badge_emissions WHERE user_id = $1`, who.ID)
	}
	path := api.Path("editions", s.Edition.ID, "/badges/print")
	printed := func(query string) map[uuid.UUID]models.BadgePrintItem {
		t.Helper()
		out := map[uuid.UUID]models.BadgePrintItem{}
		for _, item := range s.Owner.Call(http.MethodGet, path+query, nil).Read[struct{ Items []models.BadgePrintItem }](http.StatusOK).Items {
			out[item.UserID] = item
		}
		return out
	}

	all := printed("")
	if len(all) != 2 {
		t.Fatalf("printed %+v, want ana's and the staff's", all)
	}
	if got := all[ana.ID]; got.TemplateID != nil || got.ActionURL == "" || got.EditionName != s.Edition.Name || got.EventName != s.Event.FullName || len(got.DesignData) != 0 {
		t.Errorf("ana's is %+v, want no template and what to write on it", got)
	}
	if got := all[staff.ID]; got.TemplateID == nil || got.TemplateID.String() != template || len(got.DesignData) != 0 {
		t.Errorf("the staff's is %+v, want their template, which is read apart", got)
	}
	only := printed("?emission_ids=" + badge(staff).String() + "&emission_ids=" + badge(s.Owner).String())
	if _, ok := only[staff.ID]; len(only) != 1 || !ok {
		t.Errorf("printed %+v, want only the staff's", only)
	}
	staff.Call(http.MethodGet, path, nil).Problem(http.StatusForbidden, "insufficient-role")
}
