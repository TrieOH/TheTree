package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"

	"github.com/TrieOH/ts/kit/email"

	"univents/internal/features/badges/jobs"
	"univents/models"
	"univents/ports"
)

type fixture struct {
	emissions     ports.BadgeEmissionRepo
	registrations ports.RegistrationRepo
	sent          matchers.ArgumentCaptor[email.Message]
	worker        *jobs.SendBadgeEmailWorker
	args          jobs.SendBadgeEmailArgs
}

// setup wires the worker; every send (one message, its QR inline) returns
// sendErr.
func setup(t *testing.T, emission *models.BadgeEmission, reg *models.Registration, sendErr error) fixture {
	t.Helper()
	ctrl := mock.NewMockController(t)
	f := fixture{
		emissions:     mock.Mock[ports.BadgeEmissionRepo](ctrl),
		registrations: mock.Mock[ports.RegistrationRepo](ctrl),
		sent:          mock.Captor[email.Message](),
		args:          jobs.SendBadgeEmailArgs{EmissionID: emission.ID, RegistrationID: reg.ID},
	}
	editions := mock.Mock[ports.EditionRepo](ctrl)
	events := mock.Mock[ports.EventRepo](ctrl)
	mock.When(f.emissions.GetEmission(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(emission, nil)
	mock.When(f.registrations.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(reg, nil)
	mock.When(editions.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).
		ThenReturn(&models.Edition{ID: reg.EditionID, Name: "2026"}, nil)
	mock.When(events.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).
		ThenReturn(&models.Event{FullName: "SCTI"}, nil)
	sender := mock.Mock[jobs.EmailSender](ctrl)
	mock.When(sender.SendWithInlineImage(mock.AnyContext(), f.sent.Capture(), mock.Any[email.InlineImage]())).ThenReturn(sendErr)
	f.worker = jobs.NewSendBadgeEmailWorker(f.registrations, f.emissions, editions, events, sender, "https://events.test/")
	return f
}

func confirmed() (*models.BadgeEmission, *models.Registration) {
	userID := new(uuid.New())
	reg := &models.Registration{
		ID: uuid.New(), EditionID: uuid.New(), AttendeeUserID: userID,
		AttendeeEmail: "attendee@example.com", AttendeeName: "Attendee",
		Status: models.RegistrationStatusConfirmed,
	}
	emission := &models.BadgeEmission{ID: uuid.New(), Status: models.BadgeEmissionStatusActive}
	return emission, reg
}

func TestSendBadgeEmail_SendsAndMarks(t *testing.T) {
	emission, reg := confirmed()
	f := setup(t, emission, reg, nil)

	err := f.worker.Work(context.Background(), f.args)
	if err != nil {
		t.Fatalf("Work: %v", err)
	}
	if len(f.sent.Values()) != 1 || f.sent.Values()[0].To[0] != "attendee@example.com" {
		t.Fatalf("want one email to the attendee, got %+v", f.sent.Values())
	}
	_ = mock.Verify(f.emissions, mock.Once()).MarkEmailSent(mock.AnyContext(), mock.Equal(emission.ID))
}

func TestSendBadgeEmail_AlreadySentIsNoOp(t *testing.T) {
	emission, reg := confirmed()
	sentAt := new(time.Now())
	emission.EmailSentAt = sentAt
	f := setup(t, emission, reg, nil)

	err := f.worker.Work(context.Background(), f.args)
	if err != nil {
		t.Fatalf("Work: %v", err)
	}
	if len(f.sent.Values()) != 0 {
		t.Fatalf("want no email, got %+v", f.sent.Values())
	}
}

func TestSendBadgeEmail_UnconfirmedIsNoOp(t *testing.T) {
	emission, reg := confirmed()
	reg.Status = models.RegistrationStatusPending
	f := setup(t, emission, reg, nil)

	err := f.worker.Work(context.Background(), f.args)
	if err != nil {
		t.Fatalf("Work: %v", err)
	}
	if len(f.sent.Values()) != 0 {
		t.Fatalf("want no email, got %+v", f.sent.Values())
	}
}

func TestSendBadgeEmail_SendErrorIsRetried(t *testing.T) {
	emission, reg := confirmed()
	f := setup(t, emission, reg, errors.New("smtp down"))

	err := f.worker.Work(context.Background(), f.args)
	if err == nil {
		t.Fatal("want the send error returned so the carrier retries")
	}
	_ = mock.Verify(f.emissions, mock.Never()).MarkEmailSent(mock.AnyContext(), mock.Any[uuid.UUID]())
}
