package certifications_test

import (
	"net/http"
	"testing"
	"time"
	"uuid"

	"univents/internal/testsetup/api"
	"univents/models"

	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

func certificates(f *api.API, who *api.Person, edition *models.Edition) []models.Certification {
	f.T.Helper()
	return who.Call(http.MethodGet, api.Path("editions", edition.ID, "/certifications"), nil).Read[struct{ Items []models.Certification }](http.StatusOK).Items
}

// Whoever has a ticket gets the edition's certificate, by email, once.
func TestAnEditionsCertificates(t *testing.T) {
	f := api.New(t)
	s := f.Store()
	ana := f.Attendee(s.Edition, f.Ticket(s.Owner, s.Edition, 0, nil))
	for range 2 {
		f.RunJob("cert.grant_edition", models.EditionCertificates{EditionID: s.Edition.ID})
	}
	if got := certificates(f, s.Owner, s.Edition); len(got) != 1 || got[0].UserID != ana.ID || got[0].ProgramID != nil {
		t.Fatalf("granted %+v, want one to ana", got)
	}
	// The email goes out after the job is done.
	for deadline := time.Now().Add(5 * time.Second); !certificates(f, s.Owner, s.Edition)[0].EmailSent; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the certificate wasn't emailed")
		}
	}
	if email := f.Mail.One(t); !email.IsTo(ana.Email) {
		t.Errorf("sent to %v", email.To)
	}
}

// The organizer gives a program's certificates to who went to it, with the
// template it's linked to.
func TestAProgramsCertificates(t *testing.T) {
	f := api.New(t)
	s, staff := f.Store(), f.Person()
	f.Join(s.Event, s.Owner, staff, models.EventMemberRoleStaff)
	free := f.Ticket(s.Owner, s.Edition, 0, nil)
	ana := f.Attendee(s.Edition, free)
	f.Attendee(s.Edition, free) // who doesn't go
	program, occurrence := f.Program(s.Owner, s.Edition, models.ProgramKindActivity, nil)
	ana.Call(http.MethodPost, api.Path("occurrences", occurrence.ID, "/registration"), nil).Is(http.StatusCreated)
	template := s.Owner.Call(http.MethodPost, api.Path("editions", s.Edition.ID, "/certifications/templates"), api.Object{
		"kind": models.CertificationTemplateKindProgramAttendance, "name": "Workshop", "design_data": api.Object{},
	}).Read[models.CertificationTemplate](http.StatusCreated)
	s.Owner.Call(http.MethodPost, api.Path("certifications/templates", template.ID, "/link"), api.Object{"program_id": program.ID}).Is(http.StatusCreated)
	f.Jobs.Take()

	emit := func(who *api.Person, program uuid.UUID) api.Answer {
		return who.Call(http.MethodPost, api.Path("programs", program, "/certifications/emit"), nil)
	}
	emit(staff, program.ID).Problem(http.StatusForbidden, "insufficient-role")
	emit(s.Owner, uuid.New()).Problem(http.StatusNotFound, "not-found")
	if n := len(f.Jobs.Take()); n != 0 {
		t.Errorf("refused, and queued %d jobs", n)
	}
	for range 2 {
		emit(s.Owner, program.ID).Is(http.StatusOK)
		jobs := jobstest.Args[models.ProgramCertificates](t, f.Jobs.Take(), "cert.grant_occurrence")
		if len(jobs) != 1 {
			t.Fatalf("queued %+v, want one job", jobs)
		}
		f.RunJob("cert.grant_occurrence", jobs[0])
	}
	got := certificates(f, staff, s.Edition)
	if len(got) != 1 || got[0].UserID != ana.ID || got[0].TemplateID == nil || *got[0].TemplateID != template.ID {
		t.Errorf("granted %+v, want one to ana with the program's template", got)
	}
}

// The staff sees the certificates, and admins also what went wrong with them.
func TestWhoSeesCertificates(t *testing.T) {
	f := api.New(t)
	s := f.Store()
	for role, want := range map[models.EventMemberRole][2]int{
		"":                          {http.StatusForbidden, http.StatusForbidden},
		models.EventMemberRoleStaff: {http.StatusOK, http.StatusForbidden},
		models.EventMemberRoleAdmin: {http.StatusOK, http.StatusOK},
		models.EventMemberRoleOwner: {http.StatusOK, http.StatusOK},
	} {
		who := f.Person()
		if role != "" {
			f.Join(s.Event, s.Owner, who, role)
		}
		for i, path := range []string{"/certifications", "/certifications/emission-errors"} {
			if got := who.Call(http.MethodGet, api.Path("editions", s.Edition.ID, path), nil).Status; got != want[i] {
				t.Errorf("%q gets %d from %s, want %d", role, got, path, want[i])
			}
		}
	}
	f.Exec(`INSERT INTO cert_emission_errors (edition_id, user_id, error_message) VALUES ($1, $2, 'boom')`, s.Edition.ID, uuid.New())
	if got := s.Owner.Call(http.MethodGet, api.Path("editions", s.Edition.ID, "/certifications/emission-errors"), nil).Read[struct{ Items []api.Object }](http.StatusOK).Items; len(got) != 1 {
		t.Errorf("listed %+v, want what went wrong", got)
	}
}
