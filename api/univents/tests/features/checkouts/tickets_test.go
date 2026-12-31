package checkouts_test

import (
	"net/http"
	"strings"
	"testing"

	"univents/internal/testsetup/api"
	"univents/models"

	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

// holder is whose account a ticket is tied to, "" for nobody's yet.
func holder(t *testing.T, f *api.API, email string) string {
	t.Helper()
	return f.Database.One[string](t, `SELECT coalesce(attendee_user_id::text, '') FROM registrations WHERE attendee_email = $1`, email)
}

func myTicket(f *api.API, who *api.Person, s *api.Store) api.Answer {
	f.T.Helper()
	return who.Call(http.MethodGet, api.Path("editions", s.Edition.ID, "/my-ticket"), nil)
}

// Everybody has one ticket, whoever pays for it, from the moment it's held.
func TestOneTicketForEachPerson(t *testing.T) {
	f := api.New(t)
	s, ana, bia, caio := f.Store(), f.PersonAt("ana@example.com"), f.PersonAt("bia@example.com"), f.Person()
	free := f.Ticket(s.Owner, s.Edition, 0, nil)

	f.Buy(ana, s.Edition, api.ForTicket(free, ana.Email))
	f.Buy(bia, s.Edition, api.ForTicket(s.Ticket, bia.Email), api.ForTicket(s.Ticket, "friend@example.com")) // to pay
	f.Checkout(ana, s.Edition, api.ForTicket(s.Ticket, ana.Email)).Problem(http.StatusConflict, "person-has-ticket")
	for _, email := range []string{ana.Email, bia.Email, "friend@example.com"} {
		f.Checkout(caio, s.Edition, api.ForTicket(s.Ticket, email)).Problem(http.StatusConflict, "person-has-ticket")
	}

	for who, want := range map[*api.Person]models.RegistrationStatus{ana: models.RegistrationStatusConfirmed, bia: models.RegistrationStatusPending} {
		if got := myTicket(f, who, s).Read[models.MyTicket](http.StatusOK); got.Status != want {
			t.Errorf("%s has %+v, want it %s", who.Email, got, want)
		}
	}
	if got := myTicket(f, ana, s).Read[models.MyTicket](http.StatusOK).TicketType; got.ID != free.ID || got.PriceCents != 0 {
		t.Errorf("ana's is %+v, want the free one", got)
	}
	myTicket(f, caio, s).Is(http.StatusNoContent)
}

// A gift is tied to the account that proved the address, when there is one.
func TestWhoAGiftIsTiedTo(t *testing.T) {
	f := api.New(t)
	s, bia, squatter := f.Store(), f.PersonAt("bia@example.com"), f.PersonAt("squatter@example.com")
	squatter.Unverify()
	claimed := api.ForTicket(s.Ticket, squatter.Email)
	claimed["attendee"].(api.Object)["user_id"] = squatter.ID //nolint:forcetypeassert // it's above

	f.Buy(f.Person(), s.Edition, api.ForTicket(s.Ticket, bia.Email), api.ForTicket(s.Ticket, " Nobody@Example.com "))
	f.Buy(f.Person(), s.Edition, claimed)
	for email, want := range map[string]string{bia.Email: bia.ID.String(), "nobody@example.com": "", squatter.Email: ""} {
		if got := holder(t, f, email); got != want {
			t.Errorf("the ticket of %s is tied to %q, want %q", email, got, want)
		}
	}
	myTicket(f, bia, s).Is(http.StatusOK)
}

// Their own address is always theirs: before they prove it, and when somebody
// else has an account with it.
func TestTheirOwnTicketIsNoGift(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.PersonAt("ana@example.com")
	f.PersonAt("ana@example.com")
	ana.Unverify()
	free := f.Ticket(s.Owner, s.Edition, 0, nil) // which can't be gifted
	f.Jobs.Take()
	f.Buy(ana, s.Edition, api.ForTicket(free, " "+strings.ToUpper(ana.Email)+" "))
	if got := holder(t, f, ana.Email); got != ana.ID.String() {
		t.Errorf("tied to %q, want ana", got)
	}
	if gifts := jobstest.Args[models.GiftEmail](t, f.Jobs.Take(), "gifts.send_email"); len(gifts) != 0 {
		t.Errorf("emailed as a gift: %+v", gifts)
	}
}

func TestAFreeTicketIsNoGift(t *testing.T) {
	f := api.New(t)
	s, ana, bia := f.Store(), f.Person(), f.Person()
	free := f.Ticket(s.Owner, s.Edition, 0, nil)
	for _, email := range []string{bia.Email, "nobody@example.com"} {
		f.Checkout(ana, s.Edition, api.ForTicket(free, email)).Problem(http.StatusBadRequest, "free-ticket-gift")
	}
	if n := f.Database.Count(t, `registrations`); n != 0 {
		t.Errorf("%d tickets were given", n)
	}
	// With one to pay for a friend, it's fine.
	f.Buy(ana, s.Edition, api.ForTicket(free, ana.Email), api.ForTicket(s.Ticket, bia.Email))
}

// Whoever makes an account after the gift claims it by reading their ticket. The
// badge comes once it's paid.
func TestClaimingAGift(t *testing.T) {
	f := api.New(t)
	s := f.Store()
	paid := f.Buy(f.Person(), s.Edition, api.ForTicket(s.Ticket, "paid@example.com"))
	f.Paid(paid.PurchaseID)
	f.Buy(f.Person(), s.Edition, api.ForTicket(s.Ticket, "unpaid@example.com"))
	for email, want := range map[string]struct {
		status models.RegistrationStatus
		badges int
	}{"paid@example.com": {models.RegistrationStatusConfirmed, 1}, "unpaid@example.com": {models.RegistrationStatusPending, 0}} {
		who := f.PersonAt(email)
		got := myTicket(f, who, s).Read[models.MyTicket](http.StatusOK)
		if got.Status != want.status || got.TicketType.ID != s.Ticket.ID || holder(t, f, email) != who.ID.String() {
			t.Errorf("%s claimed %+v", email, got)
		}
		if n := f.Database.Count(t, `badge_emissions WHERE user_id = $1`, who.ID); n != want.badges {
			t.Errorf("%s has %d badges, want %d", email, n, want.badges)
		}
	}
}
