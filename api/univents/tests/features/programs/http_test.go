package programs_test

import (
	"net/http"
	"testing"
	"time"
	"uuid"

	"univents/internal/testsetup/api"
	"univents/models"
)

// fixture is a program that people with a ticket go to, and somebody of the
// event's staff.
type fixture struct {
	*api.API

	owner, staff *api.Person
	event        *models.Event
	edition      *models.Edition
	ticket       *models.TicketType // free
	program      *models.Program
	path         string // of when it happens
}

func newFixture(t *testing.T, kind models.ProgramKind, capacity *int) *fixture {
	t.Helper()
	f := &fixture{API: api.New(t)}
	f.owner, f.staff = f.Person(), f.Person()
	f.event = f.Event(f.owner)
	f.Join(f.event, f.owner, f.staff, models.EventMemberRoleStaff)
	f.edition = f.Edition(f.owner, f.event)
	f.ticket = f.Ticket(f.owner, f.edition, 0, nil)
	program, occurrence := f.Program(f.owner, f.edition, kind, capacity)
	f.program, f.path = program, api.Path("occurrences", occurrence.ID, "")
	return f
}

func (f *fixture) attendee() *api.Person {
	f.T.Helper()
	return f.Attendee(f.edition, f.ticket)
}

// unpaid is somebody whose ticket waits to be paid.
func (f *fixture) unpaid() *api.Person {
	f.T.Helper()
	who := f.attendee()
	f.Exec(`UPDATE registrations SET status = 'pending' WHERE attendee_user_id = $1`, who.ID)
	return who
}

func (f *fixture) signUp(who *api.Person) api.Answer {
	f.T.Helper()
	return who.Call(http.MethodPost, f.path+"/registration", nil)
}

func (f *fixture) dropOut(who *api.Person) api.Answer {
	f.T.Helper()
	return who.Call(http.MethodDelete, f.path+"/registration", nil)
}

// scan checks somebody in, by whoever has the scanner.
func (f *fixture) scan(by, who *api.Person) api.Answer {
	f.T.Helper()
	return by.Call(http.MethodPost, f.path+"/check-in", api.Object{"attendee_id": who.ID})
}

func (f *fixture) mark(by *api.Person, participation uuid.UUID) api.Answer {
	f.T.Helper()
	return by.Call(http.MethodPost, api.Path("participations", participation, "/mark-attended"), nil)
}

func in(answer api.Answer, status int) models.ProgramParticipation {
	return answer.Read[models.ProgramParticipation](status)
}

// participants are who the staff sees, by their account.
func (f *fixture) participants() map[uuid.UUID]models.ProgramParticipant {
	f.T.Helper()
	out := map[uuid.UUID]models.ProgramParticipant{}
	for _, p := range f.staff.Call(http.MethodGet, f.path+"/participants", nil).Read[struct{ Items []models.ProgramParticipant }](http.StatusOK).Items {
		if p.AttendeeUserID != nil {
			out[*p.AttendeeUserID] = p
		}
	}
	return out
}

// left is how much room the store says there is.
func (f *fixture) left() int {
	f.T.Helper()
	for _, item := range f.Call(http.MethodGet, api.Path("editions", f.edition.ID, "/store/stock"), nil).Read[struct{ Items []models.StoreStockItem }](http.StatusOK).Items {
		if item.ItemType == "program_occurrence" && item.Stock != nil {
			return *item.Stock
		}
	}
	f.T.Fatal("the store doesn't list the program")
	return 0
}

func (f *fixture) wantLeft(want int) {
	f.T.Helper()
	if got := f.left(); got != want {
		f.T.Errorf("there is room for %d, want %d", got, want)
	}
}

// ── signing up ────────────────────────────────────────────────────────────

func TestSigningUp(t *testing.T) {
	f := newFixture(t, models.ProgramKindActivity, new(2))
	ana, bia, caio := f.attendee(), f.attendee(), f.attendee()
	if got := in(f.signUp(ana), http.StatusCreated).Status; got != models.ProgramParticipationStatusRegistered {
		t.Errorf("signed up as %s", got)
	}
	f.signUp(ana).Problem(http.StatusConflict, "already-registered")
	f.wantLeft(1)
	f.signUp(bia).Is(http.StatusCreated)
	f.signUp(caio).Problem(http.StatusConflict, "occurrence-full")

	// Dropping out frees the place, and is kept: signing up again is another.
	if got := in(f.dropOut(ana), http.StatusOK).Status; got != models.ProgramParticipationStatusCancelled {
		t.Errorf("dropped out as %s", got)
	}
	f.wantLeft(1)
	f.signUp(ana).Is(http.StatusCreated)
	if n := f.Database.Count(t, `program_participations`); n != 3 {
		t.Errorf("%d participations, want ana's two and bia's", n)
	}
	f.wantLeft(0)

	// Who came can't drop out.
	if got := in(f.mark(f.staff, f.participants()[bia.ID].ID), http.StatusOK).Status; got != models.ProgramParticipationStatusAttended {
		t.Errorf("marked as %s", got)
	}
	f.dropOut(bia).Problem(http.StatusConflict, "registration-locked")
	f.dropOut(ana).Is(http.StatusOK)
}

func TestSigningUpNeedsATicket(t *testing.T) {
	f := newFixture(t, models.ProgramKindActivity, new(2))
	f.signUp(f.Person()).Problem(http.StatusForbidden, "ticket-required-for-activity")
	f.signUp(f.unpaid()).Problem(http.StatusForbidden, "ticket-required-for-activity")
	f.attendee().Call(http.MethodPost, api.Path("occurrences", uuid.New(), "/registration"), nil).Problem(http.StatusNotFound, "not-found")
	f.wantLeft(2)
}

// The capacity that counts is the one there is once it's their turn.
func TestSigningUpWhileTheCapacityChanges(t *testing.T) {
	f := newFixture(t, models.ProgramKindActivity, new(10))
	ana := f.attendee()
	f.Meanwhile(`UPDATE program_occurrences SET max_capacity = 0`, func() {
		if got := f.signUp(ana).Status; got != http.StatusConflict {
			t.Errorf("answered %d, want it full", got)
		}
	})
}

// Who dropped out didn't take part, so they get no certificate.
func TestWhoTookPart(t *testing.T) {
	f := newFixture(t, models.ProgramKindActivity, nil)
	ana, bia := f.attendee(), f.attendee()
	f.signUp(ana).Is(http.StatusCreated)
	f.dropOut(ana).Is(http.StatusOK)
	f.signUp(bia).Is(http.StatusCreated)
	f.RunJob("cert.grant_occurrence", models.ProgramCertificates{EditionID: f.edition.ID, ProgramID: f.program.ID})
	if got := f.Database.All[uuid.UUID](t, `SELECT user_id FROM certifications`); len(got) != 1 || got[0] != bia.ID {
		t.Errorf("certified %v, want only bia", got)
	}
}

// ── who may go ────────────────────────────────────────────────────────────

// A program can be for a level of ticket, or for the staff, whether people sign
// up or are scanned.
func TestWhoAProgramIsFor(t *testing.T) {
	for kind, enter := range map[models.ProgramKind]func(*fixture, *api.Person) api.Answer{
		models.ProgramKindActivity:   (*fixture).signUp,
		models.ProgramKindCheckpoint: func(f *fixture, who *api.Person) api.Answer { return f.scan(f.staff, who) },
	} {
		t.Run(string(kind), func(t *testing.T) {
			f := newFixture(t, kind, nil)
			ana, bia := f.attendee(), f.attendee()
			patch := func(path string, body api.Object) { f.owner.Call(http.MethodPatch, path, body).Is(http.StatusOK) }
			entered := func(who *api.Person) {
				t.Helper()
				if got := enter(f, who); got.Status/100 != 2 {
					t.Errorf("answered %d: %s", got.Status, got.Body)
				}
			}
			patch(api.Path("programs", f.program.ID, ""), api.Object{"min_access_level": 2})
			enter(f, ana).Problem(http.StatusForbidden, "access-level")
			patch(api.Path("ticket-types", f.ticket.ID, ""), api.Object{"access_level": 2})
			entered(ana)

			patch(api.Path("programs", f.program.ID, ""), api.Object{"staff_only": true})
			enter(f, bia).Problem(http.StatusForbidden, "insufficient-role")
			f.Join(f.event, f.owner, bia, models.EventMemberRoleStaff)
			entered(bia)
		})
	}
}

// ── being there ───────────────────────────────────────────────────────────

// A checkpoint takes whoever has a ticket, as often as they pass.
func TestPassingACheckpoint(t *testing.T) {
	f := newFixture(t, models.ProgramKindCheckpoint, nil)
	ana := f.attendee()
	first, again := in(f.scan(f.staff, ana), http.StatusOK), in(f.scan(f.staff, ana), http.StatusOK)
	if first.Status != models.ProgramParticipationStatusAttended || again.ID != first.ID || !again.CreatedAt.Equal(first.CreatedAt) || again.UpdatedAt != nil {
		t.Errorf("passed as %+v and then %+v, want the first time to stay", first, again)
	}
	if got := f.participants(); len(got) != 1 || got[ana.ID].ID != first.ID {
		t.Errorf("the staff sees %+v", got)
	}

	f.scan(ana, ana).Problem(http.StatusForbidden, "insufficient-role")
	f.scan(f.staff, f.Person()).Problem(http.StatusForbidden, "ticket-required-for-checkpoint")
	f.scan(f.staff, f.unpaid()).Problem(http.StatusConflict, "ticket-payment-pending") // the staff can tell them apart
	f.staff.Call(http.MethodPost, api.Path("occurrences", uuid.New(), "/check-in"), api.Object{"attendee_id": ana.ID}).Problem(http.StatusNotFound, "not-found")
	_, activity := f.Program(f.owner, f.edition, models.ProgramKindActivity, nil)
	f.staff.Call(http.MethodPost, api.Path("occurrences", activity.ID, "/check-in"), api.Object{"attendee_id": ana.ID}).Problem(http.StatusBadRequest, "check-in-not-checkpoint")
}

// Who signed up came when they were first marked.
func TestMarkingWhoCame(t *testing.T) {
	f := newFixture(t, models.ProgramKindActivity, nil)
	ana, bia := f.attendee(), f.attendee()
	signedUp := in(f.signUp(ana), http.StatusCreated).ID
	f.mark(bia, signedUp).Problem(http.StatusForbidden, "insufficient-role")
	f.mark(f.staff, uuid.New()).Problem(http.StatusNotFound, "not-found")

	first, again := in(f.mark(f.staff, signedUp), http.StatusOK), in(f.mark(f.staff, signedUp), http.StatusOK)
	for what, at := range map[string]*time.Time{"marking again": again.UpdatedAt, "the staff's list": f.participants()[ana.ID].UpdatedAt} {
		if first.UpdatedAt == nil || at == nil || !at.Equal(*first.UpdatedAt) {
			t.Errorf("%s says %v, want %v", what, at, first.UpdatedAt)
		}
	}

	droppedOut := in(f.signUp(bia), http.StatusCreated).ID
	f.dropOut(bia).Is(http.StatusOK)
	f.mark(f.staff, droppedOut).Problem(http.StatusConflict, "participation-cancelled")
}
