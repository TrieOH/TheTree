package events_test

import (
	"net/http"
	"testing"

	"univents/internal/testsetup/api"
	"univents/models"
)

const (
	nobody = models.EventMemberRole("")
	staff  = models.EventMemberRoleStaff
	admin  = models.EventMemberRoleAdmin
	owner  = models.EventMemberRoleOwner // who made the event, or whom they made one too
)

// roles are what everybody is in an event.
func roles(f *api.API, by *api.Person, event *models.Event) map[string]models.EventMemberRole {
	f.T.Helper()
	out := map[string]models.EventMemberRole{}
	for _, member := range by.Call(http.MethodGet, api.Path("events", event.ID, "/members"), nil).Read[struct{ Items []models.EventMember }](http.StatusOK).Items {
		out[member.UserID.String()] = member.Role
	}
	return out
}

func TestMakingAnEvent(t *testing.T) {
	f := api.New(t)
	ana := f.Person()
	event := ana.Call(http.MethodPost, "/events", api.Object{"full_name": "SCTI", "slug": "scti"}).Read[models.Event](http.StatusCreated)
	if event.OwnerID != ana.ID || event.Slug != "scti" || event.Status != models.EventStatusDraft {
		t.Errorf("made %+v, want a draft of ana's", event)
	}
	if got := roles(f, ana, &event); len(got) != 1 || got[ana.ID.String()] != owner {
		t.Errorf("its members are %v, want ana as the owner", got)
	}

	// Without an owner, there's no event.
	f.Exec(`ALTER TABLE event_members ADD CONSTRAINT nobody_else CHECK (false) NOT VALID`)
	ana.Call(http.MethodPost, "/events", api.Object{"full_name": "SCTI", "slug": "another"}).Is(http.StatusInternalServerError)
	if n := f.Database.Count(t, `events`); n != 1 {
		t.Errorf("there are %d events, want only the first", n)
	}
}

// Admins add people, and only an owner makes another.
func TestWhoAddsWhom(t *testing.T) {
	f := api.New(t)
	founder := f.Person()
	event := f.Event(founder)
	for name, add := range map[string]struct {
		by, as models.EventMemberRole
		status int
	}{
		"staff adds staff":     {staff, staff, http.StatusForbidden},
		"an admin adds owners": {admin, owner, http.StatusForbidden},
		"an admin adds admins": {admin, admin, http.StatusCreated},
		"an owner adds owners": {owner, owner, http.StatusCreated},
	} {
		t.Run(name, func(t *testing.T) {
			by, who := f.Person(), f.Person()
			f.Join(event, founder, by, add.by)
			want := nobody
			if by.Call(http.MethodPost, api.Path("events", event.ID, "/members"), api.Object{"email": who.Email, "role": add.as}).Is(add.status); add.status == http.StatusCreated {
				want = add.as
			}
			if got := roles(f, founder, event)[who.ID.String()]; got != want {
				t.Errorf("became %q, want %q", got, want)
			}
		})
	}
}

func TestWhoRemovesWhom(t *testing.T) {
	f := api.New(t)
	founder := f.Person()
	event := f.Event(founder)
	const theFounder = models.EventMemberRole("the founder")
	for name, remove := range map[string]struct {
		by, who models.EventMemberRole
		problem string
	}{
		"staff removes staff":          {staff, staff, "insufficient-role"},
		"an admin removes staff":       {admin, staff, ""},
		"an owner removes staff":       {owner, staff, ""},
		"an admin removes nobody":      {admin, nobody, ""},
		"an admin removes an owner":    {admin, owner, "insufficient-role"},
		"an owner removes an owner":    {owner, owner, ""},
		"an admin removes the founder": {admin, theFounder, "remove-event-owner"},
		"an owner removes the founder": {owner, theFounder, "remove-event-owner"},
	} {
		t.Run(name, func(t *testing.T) {
			by, who := f.Person(), f.Person()
			f.Join(event, founder, by, remove.by)
			switch remove.who {
			case theFounder:
				who = founder
			case nobody:
			default:
				f.Join(event, founder, who, remove.who)
			}
			before := roles(f, founder, event)[who.ID.String()]
			answer := by.Call(http.MethodDelete, api.Path("events", event.ID, "/members/"+who.ID.String()), nil)
			after := roles(f, founder, event)[who.ID.String()]
			switch remove.problem {
			case "":
				if answer.Is(http.StatusNoContent); after != nobody {
					t.Errorf("is still %q", after)
				}
			default:
				if answer.Problem(answer.Status, remove.problem); after != before {
					t.Errorf("went from %q to %q", before, after)
				}
			}
		})
	}
}
