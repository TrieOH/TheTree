package badges_test

import (
	"context"
	"testing"
	"uuid"

	"univents/internal/testsetup"
	"univents/models"
)

// seedBadge gives a badge to the holder of a confirmed ticket.
func seedBadge(t *testing.T, w *testsetup.World) models.BadgeEmail {
	t.Helper()
	reg := w.Registration(w.Ticket(w.Edition(w.Event()), 1000, nil), uuid.New(), models.RegistrationStatusConfirmed)
	emission, err := w.Badges.EmitForConfirmedRegistration(context.Background(), reg.ID)
	if err != nil {
		t.Fatalf("emit badge: %v", err)
	}
	return models.BadgeEmail{EmissionID: emission.ID, RegistrationID: reg.ID}
}

func badgeEmailed(w *testsetup.World) bool {
	return testsetup.Read[bool](w, "SELECT email_sent_at IS NOT NULL FROM badge_emissions")
}

func TestSendBadgeEmail_SendsAndMarks(t *testing.T) {
	w := testsetup.New(t)
	args := seedBadge(t, w)

	// The second run is a retry: the email goes out once.
	for range 2 {
		err := w.Badges.SendEmail(context.Background(), args)
		if err != nil {
			t.Fatalf("Work: %v", err)
		}
	}
	to := testsetup.Read[string](w, "SELECT attendee_email FROM registrations")
	if got := w.Sent(); len(got) != 1 || got[0].To[0] != to {
		t.Fatalf("want one email to the attendee, got %+v", got)
	}
	if !badgeEmailed(w) {
		t.Fatal("the emission isn't marked as emailed")
	}
}
