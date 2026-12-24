package certifications_test

import (
	"errors"
	"slices"
	"testing"
	"uuid"

	certifications "univents/internal/features/certifications"
	"univents/internal/jobs"
	"univents/internal/sqlc"
	"univents/internal/testseed"
	"univents/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

func newOps(w *testseed.World) *certifications.Operations {
	return certifications.New(certifications.Deps{DB: w.DB, Jobs: w.Jobs, Authz: w.Authz})
}

func TestEmitProgramCertifications(t *testing.T) {
	w := testseed.New(t)
	event := w.Event()
	program := w.Program(w.Edition(event), models.ProgramKindActivity)
	staff := uuid.New()
	w.Member(event, staff, models.EventMemberRoleStaff)
	enqueued := func() []jobs.GrantCertsForOccurrenceArgs {
		return testseed.Enqueued[jobs.GrantCertsForOccurrenceArgs](w)
	}

	_, err := newOps(w).EmitProgramCertifications(testseed.As(staff), program.ID)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("staff: err = %v, want insufficient role", err)
	}
	_, err = newOps(w).EmitProgramCertifications(testseed.As(event.OwnerID), uuid.New())
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("unknown program: err = %v, want not found", err)
	}
	if got := enqueued(); len(got) != 0 {
		t.Fatalf("enqueued %+v, want no job for either", got)
	}

	res, err := newOps(w).EmitProgramCertifications(testseed.As(event.OwnerID), program.ID)
	if err != nil {
		t.Fatalf("EmitProgramCertifications: %v", err)
	}
	if res.ProgramID != program.ID || !res.Queued {
		t.Errorf("result = %+v, want the program queued", res)
	}
	want := []jobs.GrantCertsForOccurrenceArgs{{EditionID: program.EditionID, ProgramID: program.ID}}
	if got := enqueued(); !slices.Equal(got, want) {
		t.Errorf("enqueued %+v, want %+v", got, want)
	}
}

// TestListAuthz — the edition's certifications need staff, its emission
// errors admin; non-members get neither.
func TestListAuthz(t *testing.T) {
	w := testseed.New(t)
	event := w.Event()
	edition := w.Edition(event)
	reg := w.Registration(w.Ticket(edition, 0, nil), uuid.New(), models.RegistrationStatusConfirmed)
	ctx := testseed.As(event.OwnerID)
	_, err := w.DB.CreateCertification(ctx, sqlc.CreateCertificationParams{EditionID: edition.ID, RegistrationID: reg.ID, UserID: *reg.AttendeeUserID, VerificationHash: "hash"})
	if err != nil {
		t.Fatalf("certify: %v", err)
	}
	err = w.DB.RecordCertEmissionError(ctx, sqlc.RecordCertEmissionErrorParams{EditionID: edition.ID, UserID: uuid.New(), ErrorMessage: "boom"})
	if err != nil {
		t.Fatalf("record emission error: %v", err)
	}

	for name, tc := range map[string]struct {
		role                  models.EventMemberRole
		listCerts, listErrors bool
	}{
		"non-member": {},
		"staff":      {models.EventMemberRoleStaff, true, false},
		"admin":      {models.EventMemberRoleAdmin, true, true},
		"owner":      {models.EventMemberRoleOwner, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			caller := uuid.New()
			if tc.role != "" {
				w.Member(event, caller, tc.role)
			}
			list, err := newOps(w).ListEditionCertifications(testseed.As(caller), edition.ID)
			checkList(t, "certifications", tc.listCerts, len(list), err)
			emissionErrors, err := newOps(w).ListCertificationEmissionErrors(testseed.As(caller), edition.ID)
			checkList(t, "emission errors", tc.listErrors, len(emissionErrors), err)
		})
	}
}

func checkList(t *testing.T, what string, allowed bool, n int, err error) {
	t.Helper()
	if allowed && (err != nil || n != 1) {
		t.Errorf("%s: want 1 item, got %d, err %v", what, n, err)
	}
	if !allowed && (!errors.Is(err, libauthz.ErrInsufficientRole) || n != 0) {
		t.Errorf("%s: want insufficient role, got %d items, err %v", what, n, err)
	}
}
