package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"univents/internal/jobs"
	"univents/internal/sqlc"
	"univents/internal/testseed"
	"univents/models"
)

// TestGrantCerts_EmailMustNotShareTheTx is the regression guard for the pgx
// "conn busy" bug: certificates are emailed asynchronously with the caller's
// context. When the job runs inside a transaction, the email's reads must
// use the pool instead of racing the caller's transaction connection. Here
// they only start once the transaction is over: on its connection they would
// fail, and no email would go out.
func TestGrantCerts_EmailMustNotShareTheTx(t *testing.T) {
	first := testseed.New(t)
	edition := first.Edition(first.Event())
	first.Registration(first.Ticket(edition, 1000, nil), uuid.New(), models.RegistrationStatusConfirmed)

	over := make(chan struct{})
	w := first.Hook(func(sql string) error {
		if testseed.IsQuery(sql, "GetEditionByID") { // the email's first read
			<-over
		}
		return nil
	})
	sender, sent := newSender(t, nil)

	rollback := errors.New("roll back")
	err := w.Tx.WithinTx(context.Background(), func(ctx context.Context) error {
		err := w.WorkIn(ctx, sender, jobs.GrantCertsForEditionArgs{EditionID: edition.ID})
		if err != nil {
			t.Errorf("Work: %v", err)
		}
		n, err := w.DB.ListCertificationsByEdition(ctx, edition.ID)
		if err != nil || len(n) != 1 {
			t.Errorf("certifications in the tx = %v (%v), want one", n, err)
		}
		return rollback
	})
	close(over)
	if !errors.Is(err, rollback) {
		t.Fatalf("tx: %v", err)
	}
	if n := testseed.Read[int64](w, "SELECT count(*) FROM certifications"); n != 0 {
		t.Fatalf("setup broken: the job should have used the caller's tx, and %d certs outlived it", n)
	}

	for deadline := time.Now().Add(5 * time.Second); len(sent.Values()) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no email: its reads ran on the caller's tx connection")
		}
	}
}

// TestGrantCerts_ProgramGrantsOncePerParticipant pins the program job: who
// attended gets a certificate with the template linked to the program, and a
// second run grants nothing new.
func TestGrantCerts_ProgramGrantsOncePerParticipant(t *testing.T) {
	ctx := context.Background()
	w := testseed.New(t)
	edition := w.Edition(w.Event())
	program := w.Program(edition, models.ProgramKindActivity)
	occurrence := w.Occurrence(program, nil)
	reg := w.Registration(w.Ticket(edition, 1000, nil), uuid.New(), models.RegistrationStatusConfirmed)
	_, err := w.DB.UpsertParticipationAttended(ctx, sqlc.UpsertParticipationAttendedParams{EditionID: edition.ID, OccurrenceID: occurrence.ID, RegistrationID: reg.ID})
	if err != nil {
		t.Fatalf("attend: %v", err)
	}
	template, err := w.DB.CreateCertificationTemplate(ctx, sqlc.CreateCertificationTemplateParams{
		EditionID: edition.ID, Kind: models.CertificationTemplateKindProgramAttendance, Name: "Workshop", DesignData: []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("create template: %v", err)
	}
	err = w.DB.CreateCertificationTemplateProgram(ctx, sqlc.CreateCertificationTemplateProgramParams{TemplateID: template.ID, ProgramID: program.ID})
	if err != nil {
		t.Fatalf("link template: %v", err)
	}

	sender, _ := newSender(t, nil)
	for range 2 {
		err = w.Work(sender, jobs.GrantCertsForOccurrenceArgs{EditionID: edition.ID, ProgramID: program.ID})
		if err != nil {
			t.Fatalf("Work: %v", err)
		}
	}
	certs, err := w.DB.ListCertificationsByEdition(ctx, edition.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(certs) != 1 || certs[0].UserID != *reg.AttendeeUserID || certs[0].TemplateID == nil || *certs[0].TemplateID != template.ID {
		t.Fatalf("certs = %+v, want one for the participant, from the program's template", certs)
	}
}
