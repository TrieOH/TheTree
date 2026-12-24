package badges_test

import (
	"context"
	"slices"
	"testing"
	"uuid"

	"univents/internal/jobs"
	"univents/internal/testseed"
	"univents/models"
)

func TestEmitForConfirmedRegistration_EmailsThroughTheQueue(t *testing.T) {
	w := testseed.New(t)
	userID := uuid.New()
	reg := w.Registration(w.Ticket(w.Edition(w.Event()), 1000, nil), userID, models.RegistrationStatusConfirmed)

	emission := emit(t, w, reg)
	if emission.EditionID != reg.EditionID || emission.UserID != userID || emission.Origin != models.BadgeEmissionOriginParticipant {
		t.Errorf("unexpected emission: %+v", emission)
	}
	if emission.RegistrationID == nil || *emission.RegistrationID != reg.ID {
		t.Errorf("registration_id = %v, want %s", emission.RegistrationID, reg.ID)
	}
	want := []jobs.SendBadgeEmailArgs{{EmissionID: emission.ID, RegistrationID: reg.ID}}
	if got := testseed.Enqueued[jobs.SendBadgeEmailArgs](w); !slices.Equal(got, want) {
		t.Errorf("enqueued %+v, want %+v", got, want)
	}
}

// TestEmitForConfirmedRegistration_Skips pins who gets no badge: a ticket
// nobody paid for, and an email-only gift, whose attendee has no profile to
// attach the badge to. Emission resumes once the recipient claims it.
func TestEmitForConfirmedRegistration_Skips(t *testing.T) {
	w := testseed.New(t)
	ticket := w.Ticket(w.Edition(w.Event()), 1000, nil)
	for name, reg := range map[string]*models.Registration{
		"pending":     w.Registration(ticket, uuid.New(), models.RegistrationStatusPending),
		"accountless": w.Gift(ticket, "friend@example.com", models.RegistrationStatusConfirmed),
	} {
		if emission := emit(t, w, reg); emission != nil {
			t.Errorf("%s registration must not emit, got %+v", name, emission)
		}
	}
	if n := emissions(w); n != 0 {
		t.Errorf("emissions = %d, want 0", n)
	}
}

// TestBadgeReemission_FollowsTheNewRegistration pins the refund-and-rebuy
// flow on the real schema: the badge re-emitted for a second ticket points
// at it, so that ticket's refund revokes the badge, and its email mark is
// cleared so the new badge is emailed. A retry for the same ticket keeps
// the mark, and sends no second email.
func TestBadgeReemission_FollowsTheNewRegistration(t *testing.T) {
	w := testseed.New(t)
	ctx := context.Background()
	userID := uuid.New()
	ticket := w.Ticket(w.Edition(w.Event()), 1000, nil)
	refund := func(reg *models.Registration) {
		w.Exec("UPDATE registrations SET status = 'cancelled' WHERE id = $1", reg.ID)
		err := w.Badges.RevokeForRegistration(ctx, reg.ID, "refunded")
		if err != nil {
			t.Fatalf("revoke: %v", err)
		}
	}
	emails := func() int { return len(testseed.Enqueued[jobs.SendBadgeEmailArgs](w)) }

	r1 := w.Registration(ticket, userID, models.RegistrationStatusConfirmed)
	first := emit(t, w, r1)
	err := w.DB.MarkBadgeEmissionEmailSent(ctx, first.ID)
	if err != nil {
		t.Fatalf("mark email sent: %v", err)
	}
	if retry := emit(t, w, r1); retry.EmailSentAt == nil {
		t.Fatal("a retry for the same registration cleared the email mark")
	}
	if n := emails(); n != 1 {
		t.Fatalf("emails = %d after a retry, want 1", n)
	}
	refund(r1)

	r2 := w.Registration(ticket, userID, models.RegistrationStatusConfirmed)
	second := emit(t, w, r2)
	if second.ID != first.ID {
		t.Fatalf("want the same badge row reactivated, got %s and %s", first.ID, second.ID)
	}
	if second.RegistrationID == nil || *second.RegistrationID != r2.ID {
		t.Fatalf("registration_id = %v, want the new registration %s", second.RegistrationID, r2.ID)
	}
	if second.EmailSentAt != nil || second.Status != models.BadgeEmissionStatusActive {
		t.Fatalf("got email_sent_at %v, status %s; want unsent and active", second.EmailSentAt, second.Status)
	}
	if n := emails(); n != 2 {
		t.Fatalf("emails = %d, want one for each ticket", n)
	}

	refund(r2)
	got, err := w.DB.GetBadgeEmission(ctx, second.ID)
	if err != nil {
		t.Fatalf("load badge: %v", err)
	}
	if got.Status != models.BadgeEmissionStatusRevoked || got.StatusReason == nil || *got.StatusReason != "refunded" {
		t.Fatalf("status = %s (%v) after refunding the second ticket, want revoked (refunded)", got.Status, got.StatusReason)
	}
}
