package programs_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"
	"uuid"

	"univents/errs"
	programs "univents/internal/features/programs"
	"univents/internal/notify"
	"univents/internal/purchasing"
	"univents/internal/sqlc"
	"univents/internal/testseed"
	"univents/models"
)

// fixture is an occurrence of a program, the edition's ticket, three people
// who hold one, and one of the event's staff.
type fixture struct {
	*testseed.World

	ops        *programs.Operations
	event      *models.Event
	edition    *models.Edition
	ticket     *models.TicketType
	program    *models.Program
	occurrence *models.ProgramOccurrence
	regs       map[uuid.UUID]uuid.UUID // the registration of each attendee
	a, b, c    uuid.UUID
	staff      uuid.UUID
}

// newActivity is an activity with room for two.
func newActivity(t *testing.T) fixture {
	t.Helper()
	return newFixture(t, testseed.New(t), models.ProgramKindActivity, new(2))
}

// newCheckpoint is a checkpoint: pass-through, so without a capacity.
func newCheckpoint(t *testing.T) fixture {
	t.Helper()
	return newFixture(t, testseed.New(t), models.ProgramKindCheckpoint, nil)
}

func newFixture(t *testing.T, w *testseed.World, kind models.ProgramKind, capacity *int) fixture {
	t.Helper()
	fx := fixture{World: w, event: w.Event(), regs: map[uuid.UUID]uuid.UUID{}, a: uuid.New(), b: uuid.New(), c: uuid.New(), staff: uuid.New()}
	fx.ops = programs.New(programs.Deps{DB: w.DB, Authz: w.Authz, Changes: w.Changes, Tx: w.Tx})
	fx.edition = w.Edition(fx.event)
	fx.ticket = w.Ticket(fx.edition, 0, nil)
	for _, attendee := range []uuid.UUID{fx.a, fx.b, fx.c} {
		fx.regs[attendee] = w.Registration(fx.ticket, attendee, models.RegistrationStatusConfirmed).ID
	}
	fx.program = w.Program(fx.edition, kind)
	fx.occurrence = w.Occurrence(fx.program, capacity)
	w.Member(fx.event, fx.staff, models.EventMemberRoleStaff)
	return fx
}

func (fx fixture) register(attendee uuid.UUID) (*models.ProgramParticipation, error) {
	return fx.ops.RegisterOccurrence(context.Background(), testseed.Person(attendee), fx.occurrence.ID)
}

func (fx fixture) deregister(attendee uuid.UUID) (*models.ProgramParticipation, error) {
	return fx.ops.DeregisterOccurrence(context.Background(), testseed.Person(attendee), fx.occurrence.ID)
}

func (fx fixture) checkIn(actor, attendee uuid.UUID) (*models.ProgramParticipation, error) {
	return fx.ops.CheckInOccurrence(testseed.As(actor), fx.occurrence.ID, attendee)
}

// in is the participation that call gives, failing the test on an error.
func in(t *testing.T, call func() (*models.ProgramParticipation, error)) *models.ProgramParticipation {
	t.Helper()
	part, err := call()
	if err != nil {
		t.Fatalf("participation: %v", err)
	}
	return part
}

func (fx fixture) mustRegister(t *testing.T, attendee uuid.UUID) *models.ProgramParticipation {
	t.Helper()
	return in(t, func() (*models.ProgramParticipation, error) { return fx.register(attendee) })
}

func (fx fixture) mustDeregister(t *testing.T, attendee uuid.UUID) *models.ProgramParticipation {
	t.Helper()
	return in(t, func() (*models.ProgramParticipation, error) { return fx.deregister(attendee) })
}

func (fx fixture) mustMarkAttended(t *testing.T, partID uuid.UUID) *models.ProgramParticipation {
	t.Helper()
	return in(t, func() (*models.ProgramParticipation, error) {
		return fx.ops.MarkParticipationAttended(testseed.As(fx.staff), partID)
	})
}

// refused checks that err is one of the backend's named errors, answered with
// a status.
func refused(t *testing.T, err, want error, status int) {
	t.Helper()
	if !errors.Is(err, want) || statusOf(err) != status {
		t.Fatalf("err = %v (%d), want %v (%d)", err, statusOf(err), want, status)
	}
}

func refusedWith(t *testing.T, err error, status int) {
	t.Helper()
	if err == nil || statusOf(err) != status {
		t.Fatalf("err = %v, want a %d", err, status)
	}
}

// ledger is how many rows an attendee has for the occurrence: cancelled ones
// are kept, and signing up again adds one.
func (fx fixture) ledger(attendee uuid.UUID) int64 {
	return testseed.Read[int64](fx.World, "SELECT count(*) FROM program_participations WHERE occurrence_id = $1 AND registration_id = $2", fx.occurrence.ID, fx.regs[attendee])
}

// deltas are how many times the occurrence's stock changed.
func (fx fixture) deltas(t *testing.T) int {
	t.Helper()
	for _, payload := range fx.Published() {
		var n notify.StockNotification
		err := json.Unmarshal([]byte(payload), &n)
		if err != nil || n.Kind != notify.KindStock || n.EditionID != fx.edition.ID || len(n.ItemIDs) != 1 || n.ItemIDs[0] != fx.occurrence.ID {
			t.Fatalf("published %s (%v), want only the occurrence's stock", payload, err)
		}
	}
	return len(fx.Published())
}

// participant is an attendee on the staff's list.
func (fx fixture) participant(t *testing.T, attendee uuid.UUID) models.ProgramParticipant {
	t.Helper()
	list, err := fx.ops.ListOccurrenceParticipants(testseed.As(fx.staff), fx.occurrence.ID)
	if err != nil {
		t.Fatalf("participants: %v", err)
	}
	for _, p := range list {
		if p.RegistrationID == fx.regs[attendee] {
			return p
		}
	}
	t.Fatalf("participant list missing %s: %+v", attendee, list)
	return models.ProgramParticipant{}
}

// ── Sign-up ──────────────────────────────────────────────────────────────

// TestActivityRegistration_Lifecycle pins the full self-service loop on the
// real ledger: register → double-register 409 → capacity full 409 →
// deregister frees the slot → re-register appends a NEW row (append-only
// ledger) → staff marks attendance → the attendee's de-registration is
// locked (409).
func TestActivityRegistration_Lifecycle(t *testing.T) {
	fx := newActivity(t)

	if got := fx.mustRegister(t, fx.a).Status; got != models.ProgramParticipationStatusRegistered {
		t.Fatalf("status = %s, want registered", got)
	}

	// A is already in → 409. B fills the second slot; C is then full → 409.
	_, err := fx.register(fx.a)
	refused(t, err, errs.ErrAlreadyRegistered, http.StatusConflict)
	fx.mustRegister(t, fx.b)
	_, err = fx.register(fx.c)
	refused(t, err, errs.ErrOccurrenceFull, http.StatusConflict)

	// A deregisters → slot freed, then re-registers: the ledger keeps both
	// rows (append-only), the active one re-occupies the slot. C stays full.
	if got := fx.mustDeregister(t, fx.a).Status; got != models.ProgramParticipationStatusCancelled {
		t.Fatalf("status = %s, want cancelled", got)
	}
	fx.mustRegister(t, fx.a)
	if n := fx.ledger(fx.a); n != 2 {
		t.Fatalf("ledger rows = %d, want 2", n)
	}
	_, err = fx.register(fx.c)
	refused(t, err, errs.ErrOccurrenceFull, http.StatusConflict)

	// Staff marks B attended → B's de-registration is locked (409); A
	// (still registered) can drop out.
	if got := fx.mustMarkAttended(t, fx.participant(t, fx.b).ID).Status; got != models.ProgramParticipationStatusAttended {
		t.Fatalf("status = %s, want attended", got)
	}
	_, err = fx.deregister(fx.b)
	refused(t, err, errs.ErrRegistrationLocked, http.StatusConflict)
	fx.mustDeregister(t, fx.a)

	// Every sign-up and drop-out published a stock delta for the occurrence,
	// and nothing else did.
	if n := fx.deltas(t); n != 5 {
		t.Fatalf("stock deltas = %d, want 5 (register×3, deregister×2)", n)
	}
}

// TestRegisterOccurrence_Gates pins who can't sign up.
func TestRegisterOccurrence_Gates(t *testing.T) {
	fx := newActivity(t)

	_, err := fx.register(uuid.New())
	refused(t, err, errs.ErrTicketRequiredForActivity, http.StatusForbidden)

	unpaid := uuid.New()
	fx.Registration(fx.ticket, unpaid, models.RegistrationStatusPending)
	_, err = fx.register(unpaid)
	refused(t, err, errs.ErrTicketRequiredForActivity, http.StatusForbidden)

	_, err = fx.ops.RegisterOccurrence(context.Background(), testseed.Person(fx.a), uuid.New())
	refusedWith(t, err, http.StatusNotFound)

	if n := fx.deltas(t); n != 0 {
		t.Fatalf("stock deltas = %d, want 0", n)
	}
}

func TestRegisterOccurrence_Checkpoint400(t *testing.T) {
	fx := newCheckpoint(t)
	_, err := fx.register(fx.a)
	refused(t, err, errs.ErrRegisterForCheckpoint, http.StatusBadRequest)
	if n := fx.ledger(fx.a); n != 0 {
		t.Fatalf("ledger rows = %d, want 0", n)
	}
}

// TestProgramAccess pins the gates a program puts on its attendees, whether
// they sign up or a checkpoint scans them: a minimum access level on their
// ticket, and being staff for a staff-only one.
func TestProgramAccess(t *testing.T) {
	for name, enter := range map[string]struct {
		fixture func(*testing.T) fixture
		as      func(fixture, uuid.UUID) (*models.ProgramParticipation, error)
	}{
		"register": {newActivity, fixture.register},
		"check in": {newCheckpoint, func(fx fixture, attendee uuid.UUID) (*models.ProgramParticipation, error) {
			return fx.checkIn(fx.staff, attendee)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			fx := enter.fixture(t)
			fx.Exec("UPDATE programs SET min_access_level = 2")
			_, err := enter.as(fx, fx.a)
			refusedWith(t, err, http.StatusForbidden)
			fx.Exec("UPDATE ticket_types SET access_level = 2")
			in(t, func() (*models.ProgramParticipation, error) { return enter.as(fx, fx.a) })

			fx.Exec("UPDATE programs SET staff_only = true")
			_, err = enter.as(fx, fx.b)
			refusedWith(t, err, http.StatusForbidden)
			fx.Member(fx.event, fx.b, models.EventMemberRoleStaff)
			in(t, func() (*models.ProgramParticipation, error) { return enter.as(fx, fx.b) })
		})
	}
}

// TestRegisterOccurrence_FullOnLockedRow409 pins that the capacity comes from
// the locked row: one lowered after the first read still refuses the sign-up.
func TestRegisterOccurrence_FullOnLockedRow409(t *testing.T) {
	first := testseed.New(t)
	fx := newFixture(t, first.Hook(func(sql string) error {
		if testseed.IsQuery(sql, "GetProgramOccurrenceByIDForUpdate") {
			first.Exec("UPDATE program_occurrences SET max_capacity = 0")
		}
		return nil
	}), models.ProgramKindActivity, new(10))

	_, err := fx.register(fx.a)
	refused(t, err, errs.ErrOccurrenceFull, http.StatusConflict)
}

func TestDeregisterOccurrence_NotRegistered404(t *testing.T) {
	fx := newActivity(t)
	_, err := fx.deregister(fx.a)
	refused(t, err, errs.ErrNotRegistered, http.StatusNotFound)
	_, err = fx.deregister(uuid.New()) // without a ticket either
	refused(t, err, errs.ErrNotRegistered, http.StatusNotFound)
}

// TestActivityRegistration_Availability pins the one-pool capacity rule: the
// store's availability ledger counts self-service registrations.
func TestActivityRegistration_Availability(t *testing.T) {
	fx := newActivity(t)
	reserved := func() int64 {
		t.Helper()
		items, err := purchasing.Availability(context.Background(), fx.DB, fx.edition.ID)
		if err != nil {
			t.Fatalf("availability: %v", err)
		}
		for _, it := range items {
			if it.ItemType == models.PurchaseItemTypeProgramOccurrence && it.ItemID == fx.occurrence.ID {
				return it.ReservedQuantity
			}
		}
		t.Fatalf("occurrence %s missing from availability", fx.occurrence.ID)
		return 0
	}

	if got := reserved(); got != 0 {
		t.Fatalf("initial reserved = %d, want 0", got)
	}
	fx.mustRegister(t, fx.a)
	if got := reserved(); got != 1 {
		t.Fatalf("reserved after register = %d, want 1", got)
	}
	fx.mustDeregister(t, fx.a)
	if got := reserved(); got != 0 {
		t.Fatalf("reserved after deregister = %d, want 0", got)
	}
}

// TestActivityRegistration_CertsExcludeCancelled pins the behavior change:
// a dropped-out attendee must not earn the program certificate.
func TestActivityRegistration_CertsExcludeCancelled(t *testing.T) {
	fx := newActivity(t)
	fx.mustRegister(t, fx.a)
	fx.mustDeregister(t, fx.a)
	fx.mustRegister(t, fx.b)

	participants, err := fx.DB.ListDistinctParticipantsByProgram(context.Background(), fx.program.ID)
	if err != nil {
		t.Fatalf("participants by program: %v", err)
	}
	if len(participants) != 1 || participants[0].UserID != fx.b {
		t.Fatalf("cert-eligible = %+v, want only attendee B", participants)
	}
}

// TestListMyParticipations pins what an attendee sees: their active sign-ups,
// each with its program and occurrence, and nothing without a ticket.
func TestListMyParticipations(t *testing.T) {
	fx := newActivity(t)
	mine := func(user uuid.UUID) []models.MyParticipation {
		t.Helper()
		rows, err := fx.ops.ListMyParticipations(context.Background(), testseed.Person(user), fx.edition.ID)
		if err != nil {
			t.Fatalf("ListMyParticipations: %v", err)
		}
		return rows
	}

	part := fx.mustRegister(t, fx.a)
	fx.mustRegister(t, fx.b)
	fx.mustDeregister(t, fx.b)

	rows := mine(fx.a)
	if len(rows) != 1 || rows[0].ID != part.ID || rows[0].Program.ID != fx.program.ID || rows[0].Occurrence.ID != fx.occurrence.ID {
		t.Fatalf("rows = %+v, want the sign-up with its program and occurrence", rows)
	}
	if rows[0].Program.CreatedAt.IsZero() || rows[0].Occurrence.CreatedAt.IsZero() {
		t.Errorf("rows = %+v, want the program and the occurrence whole", rows)
	}
	if rows := mine(fx.b); len(rows) != 0 {
		t.Errorf("rows = %+v, want none after dropping out", rows)
	}
	if rows := mine(uuid.New()); rows != nil {
		t.Errorf("rows = %+v, want nil without a ticket", rows)
	}
}

// ── Attendance ───────────────────────────────────────────────────────────

// TestCheckpointCheckIn_Lifecycle pins the checkpoint flow on the real
// ledger: the first scan upserts an attended participation anchored to the
// attendee's edition-ticket registration, a re-scan is idempotent (never
// duplicates — the partial unique index is the conflict target), the
// attendee shows up on the staff surface, and no stock delta is published
// (check-in does not move availability).
func TestCheckpointCheckIn_Lifecycle(t *testing.T) {
	fx := newCheckpoint(t)
	scan := func() *models.ProgramParticipation {
		t.Helper()
		part := in(t, func() (*models.ProgramParticipation, error) { return fx.checkIn(fx.staff, fx.a) })
		if part.Status != models.ProgramParticipationStatusAttended || part.RegistrationID != fx.regs[fx.a] {
			t.Fatalf("participation = %+v, want attended with attendee A's ticket %s", part, fx.regs[fx.a])
		}
		if n := fx.ledger(fx.a); n != 1 {
			t.Fatalf("ledger rows = %d, want 1", n)
		}
		return part
	}

	first, again := scan(), scan()
	if !again.CreatedAt.Equal(first.CreatedAt) || again.UpdatedAt != nil {
		t.Fatalf("re-check-in times = %s, %v, want the first scan's %s", again.CreatedAt, again.UpdatedAt, first.CreatedAt)
	}
	fx.participant(t, fx.a) // the staff attendance surface shows them
	if n := fx.deltas(t); n != 0 {
		t.Fatalf("stock deltas = %d, want 0", n)
	}
}

// TestCheckpointCheckIn_Gates pins the pass gate on the real ledger: only
// event staff may check in, only holders of a paid ticket can pass, and only
// checkpoint occurrences accept check-in.
func TestCheckpointCheckIn_Gates(t *testing.T) {
	fx := newCheckpoint(t)

	_, err := fx.checkIn(fx.b, fx.a) // not staff
	refusedWith(t, err, http.StatusForbidden)
	_, err = fx.checkIn(fx.staff, uuid.New())
	refused(t, err, errs.ErrTicketRequiredForCheckpoint, http.StatusForbidden)

	// Staff can tell an unpaid ticket from no ticket at all.
	unpaid := uuid.New()
	fx.Registration(fx.ticket, unpaid, models.RegistrationStatusPending)
	_, err = fx.checkIn(fx.staff, unpaid)
	refused(t, err, errs.ErrTicketPaymentPending, http.StatusConflict)

	_, err = fx.ops.CheckInOccurrence(testseed.As(fx.staff), uuid.New(), fx.a)
	refusedWith(t, err, http.StatusNotFound)

	// Activities keep the participation-driven mark-attended flow.
	activity := fx.Occurrence(fx.Program(fx.edition, models.ProgramKindActivity), nil)
	_, err = fx.ops.CheckInOccurrence(testseed.As(fx.staff), activity.ID, fx.a)
	refused(t, err, errs.ErrCheckInNotCheckpoint, http.StatusBadRequest)
}

// Attendance that starts from a sign-up is timed by the first mark or scan.
// Repeating either keeps that time, and staff see it in the list.
func TestAttendance_KeepsTheFirstTime(t *testing.T) {
	fx := newActivity(t)
	part := fx.mustRegister(t, fx.a)

	first := fx.mustMarkAttended(t, part.ID)
	if first.UpdatedAt == nil {
		t.Fatal("the first mark has no time")
	}
	marked := fx.mustMarkAttended(t, part.ID)
	scanned, err := fx.DB.UpsertParticipationAttended(context.Background(), sqlc.UpsertParticipationAttendedParams{
		EditionID: fx.edition.ID, OccurrenceID: fx.occurrence.ID, RegistrationID: fx.regs[fx.a],
	})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for name, got := range map[string]*time.Time{"second mark": marked.UpdatedAt, "scan": scanned.UpdatedAt, "staff list": fx.participant(t, fx.a).UpdatedAt} {
		if got == nil || !got.Equal(*first.UpdatedAt) {
			t.Errorf("%s: time = %v, want the first mark's %s", name, got, first.UpdatedAt)
		}
	}
}

// TestMarkParticipationAttended_Refused pins the guards: only event staff
// mark attendance, and a cancelled participation (dropped out / refunded) can
// never be marked.
func TestMarkParticipationAttended_Refused(t *testing.T) {
	fx := newActivity(t)
	part := fx.mustRegister(t, fx.a)

	_, err := fx.ops.MarkParticipationAttended(testseed.As(fx.b), part.ID)
	refusedWith(t, err, http.StatusForbidden)
	_, err = fx.ops.MarkParticipationAttended(testseed.As(fx.staff), uuid.New())
	refusedWith(t, err, http.StatusNotFound)

	fx.mustDeregister(t, fx.a)
	_, err = fx.ops.MarkParticipationAttended(testseed.As(fx.staff), part.ID)
	refused(t, err, errs.ErrParticipationCancelled, http.StatusConflict)
}

func TestListOccurrenceParticipants_NonStaff403(t *testing.T) {
	fx := newActivity(t)
	_, err := fx.ops.ListOccurrenceParticipants(testseed.As(fx.a), fx.occurrence.ID)
	refusedWith(t, err, http.StatusForbidden)
}
