package badges_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"univents/internal/sqlc"
	"univents/internal/testrepos"
	"univents/models"

	"github.com/TrieOH/ts/kit/testdb"
)

// TestBadgeReemission_FollowsTheNewRegistration pins the refund-and-rebuy
// flow on the real schema: the badge re-emitted for a second ticket points
// at it, so that ticket's refund revokes the badge, and its email mark is
// cleared so the new badge is emailed. A retry for the same ticket keeps
// the mark.
func TestBadgeReemission_FollowsTheNewRegistration(t *testing.T) {
	pool := testdb.Postgres(t, "../../../db/migrations")
	r := testrepos.New(sqlc.New(pool))
	ctx := context.Background()
	userID := uuid.New()

	event, err := r.Events.Create(ctx, &models.Event{
		OwnerID: uuid.New(), FullName: "Badge Event", Slug: "badge-" + uuid.New().String()[:8], Status: models.EventStatusActive,
	})
	if err != nil {
		t.Fatalf("seed event: %v", err)
	}
	edition, err := r.Editions.Create(ctx, &models.Edition{
		EventID: event.ID, Name: "Badge Edition", Slug: "badge-ed-" + uuid.New().String()[:8],
		StartsAt: time.Now(), EndsAt: time.Now().Add(24 * time.Hour), CreatedBy: event.OwnerID,
	})
	if err != nil {
		t.Fatalf("seed edition: %v", err)
	}
	ticket, err := r.TicketTypes.Create(ctx, &models.TicketType{EditionID: edition.ID, Name: "Standard"})
	if err != nil {
		t.Fatalf("seed ticket type: %v", err)
	}
	register := func() uuid.UUID {
		reg, err := r.Registrations.Create(ctx, &models.Registration{
			EditionID: edition.ID, TicketTypeID: ticket.ID, PurchaserID: userID, AttendeeUserID: &userID,
			AttendeeEmail: "ana@example.com", AttendeeName: "Ana", Status: models.RegistrationStatusConfirmed,
		})
		if err != nil {
			t.Fatalf("seed registration: %v", err)
		}
		return reg.ID
	}
	emit := func(regID uuid.UUID) *models.BadgeEmission {
		em, err := r.Badges.Upsert(ctx, &models.BadgeEmission{
			EditionID: edition.ID, UserID: userID, Origin: models.BadgeEmissionOriginParticipant, RegistrationID: &regID,
		})
		if err != nil {
			t.Fatalf("upsert: %v", err)
		}
		return em
	}
	refund := func(regID uuid.UUID) {
		_, err := r.Registrations.UpdateStatus(ctx, regID, models.RegistrationStatusCancelled, nil)
		if err != nil {
			t.Fatalf("cancel registration: %v", err)
		}
		err = r.Badges.RevokeByRegistration(ctx, regID, "refunded")
		if err != nil {
			t.Fatalf("revoke: %v", err)
		}
	}

	r1 := register()
	first := emit(r1)
	err = r.Badges.MarkEmailSent(ctx, first.ID)
	if err != nil {
		t.Fatalf("mark email sent: %v", err)
	}
	if retry := emit(r1); retry.EmailSentAt == nil {
		t.Fatal("a retry for the same registration cleared the email mark")
	}
	refund(r1)

	r2 := register()
	second := emit(r2)
	if second.ID != first.ID {
		t.Fatalf("want the same badge row reactivated, got %s and %s", first.ID, second.ID)
	}
	if second.RegistrationID == nil || *second.RegistrationID != r2 {
		t.Fatalf("registration_id = %v, want the new registration %s", second.RegistrationID, r2)
	}
	if second.EmailSentAt != nil || second.Status != models.BadgeEmissionStatusActive {
		t.Fatalf("got email_sent_at %v, status %s; want unsent and active", second.EmailSentAt, second.Status)
	}

	refund(r2)
	got, err := r.Badges.GetEmission(ctx, second.ID)
	if err != nil {
		t.Fatalf("load badge: %v", err)
	}
	if got.Status != models.BadgeEmissionStatusRevoked {
		t.Fatalf("status = %s after refunding the second ticket, want revoked", got.Status)
	}
}
