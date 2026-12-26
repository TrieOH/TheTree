package jobs_test

import (
	"context"
	"strings"
	"testing"
	"uuid"

	"github.com/TrieOH/ts/kit/email"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"

	"univents/internal/jobs"
	"univents/internal/purchasing"
	"univents/internal/sqlc"
	"univents/internal/testseed"
	"univents/models"
)

// newSender mocks the SMTP seam: every send works, and the captor
// holds every message sent.
func newSender(t *testing.T) (jobs.EmailSender, matchers.ArgumentCaptor[email.Message]) {
	t.Helper()
	sender := mock.Mock[jobs.EmailSender](mock.NewMockController(t))
	sent := mock.Captor[email.Message]()
	_ = mock.When(sender.Send(mock.AnyContext(), sent.Capture())).ThenReturn(nil)
	_ = mock.When(sender.SendWithInlineImage(mock.AnyContext(), sent.Capture(), mock.Any[email.InlineImage]())).ThenReturn(nil)
	return sender, sent
}

// ── purchases.expire ─────────────────────────────────────────────────────

func expire(t *testing.T, w *testseed.World, purchaseID uuid.UUID) {
	t.Helper()
	err := w.Work(nil, jobs.ExpirePurchaseArgs{PurchaseID: purchaseID})
	if err != nil {
		t.Fatalf("expire: %v", err)
	}
}

// TestExpire_PendingExpires pins the expiry path: purchase → expired,
// materialized rows flipped (registrations/product_purchases → expired),
// stock freed, notifications fired.
func TestExpire_PendingExpires(t *testing.T) {
	w := testseed.New(t)
	order := w.Order(w.Store(), models.PurchaseStatusPending)

	expire(t, w, order.Purchase.ID)

	for table, id := range map[string]uuid.UUID{
		"purchases": order.Purchase.ID, "registrations": order.Registration.ID, "product_purchases": order.Product.ID,
	} {
		if got := w.StatusOf(table, id); got != "expired" {
			t.Fatalf("%s = %s, want expired", table, got)
		}
	}

	// Stock freed: availability returns to its base (expired purchases don't
	// count as reserved).
	avail, err := purchasing.Availability(context.Background(), w.DB, order.Purchase.EditionID)
	if err != nil {
		t.Fatalf("availability: %v", err)
	}
	for _, a := range avail {
		if a.ReservedQuantity != 0 {
			t.Fatalf("%s reserved = %d, want 0 (stock freed)", a.ItemType, a.ReservedQuantity)
		}
	}
	if got := w.Published(); len(got) != 2 || !strings.Contains(got[1], `"status":"expired"`) {
		t.Fatalf("notifications = %v, want stock + purchase.expired", got)
	}
}

// TestExpire_ApprovedMeanwhileIsNoOp pins the guard in the update itself: the
// webhook approves the purchase after the job read it pending.
func TestExpire_ApprovedMeanwhileIsNoOp(t *testing.T) {
	first := testseed.New(t)
	order := first.Order(first.Store(), models.PurchaseStatusPending)
	approved := false
	w := first.Hook(func(sql string) error {
		if !approved && testseed.IsQuery(sql, "UpdatePurchaseStatusIf") {
			approved = true
			first.Exec("UPDATE purchases SET status = 'approved' WHERE id = $1", order.Purchase.ID)
			first.Exec("UPDATE registrations SET status = 'confirmed' WHERE id = $1", order.Registration.ID)
		}
		return nil
	})

	expire(t, w, order.Purchase.ID)
	wantApproved(t, w, order)
}

func wantApproved(t *testing.T, w *testseed.World, order testseed.Order) {
	t.Helper()
	if got := w.StatusOf("purchases", order.Purchase.ID); got != "approved" {
		t.Fatalf("purchase = %s, want approved (untouched)", got)
	}
	if got := w.StatusOf("registrations", order.Registration.ID); got != "confirmed" {
		t.Fatalf("registration = %s, want confirmed (untouched)", got)
	}
	if got := w.Published(); len(got) != 0 {
		t.Fatalf("notifications = %v, want none for a no-op", got)
	}
}

// TestExpire_DoubleRunIsIdempotent pins double-run safety: the second run
// finds the purchase already expired and does nothing.
func TestExpire_DoubleRunIsIdempotent(t *testing.T) {
	w := testseed.New(t)
	order := w.Order(w.Store(), models.PurchaseStatusPending)

	expire(t, w, order.Purchase.ID)
	expire(t, w, order.Purchase.ID)

	if got := w.StatusOf("purchases", order.Purchase.ID); got != "expired" {
		t.Fatalf("status = %s, want expired", got)
	}
	if got := w.Published(); len(got) != 2 {
		t.Fatalf("notifications = %v, want the first run's only", got)
	}
}

// ── gifts.send_email ─────────────────────────────────────────────────────

// seedGift gives a confirmed ticket to an address without an account.
func seedGift(w *testseed.World) (*models.Event, *models.Registration) {
	event := w.Event(func(in *sqlc.CreateEventParams) { in.FullName = "Gift Email Test Event" })
	return event, w.Gift(w.Ticket(w.Edition(event), 1000, new(10)), "friend@example.com", models.RegistrationStatusConfirmed)
}

// TestSendGiftEmail_SendsToAccountlessRecipient pins the gifted-ticket
// email: a confirmed email-only registration gets the claim instructions at
// the recipient's address, naming the event/edition and linking the event
// page (whose my-ticket read performs the lazy claim).
func TestSendGiftEmail_SendsToAccountlessRecipient(t *testing.T) {
	w := testseed.New(t)
	event, reg := seedGift(w)
	sender, sent := newSender(t)

	err := w.Work(sender, jobs.SendGiftEmailArgs{RegistrationID: reg.ID})
	if err != nil {
		t.Fatalf("Work: %v", err)
	}

	msgs := sent.Values()
	if len(msgs) != 1 {
		t.Fatalf("sends = %d, want 1", len(msgs))
	}
	msg := msgs[0]
	if len(msg.To) != 1 || msg.To[0] != "friend@example.com" {
		t.Fatalf("to = %v, want [friend@example.com]", msg.To)
	}
	if !strings.Contains(msg.Subject, event.FullName) {
		t.Fatalf("subject = %q, want the event name", msg.Subject)
	}
	for _, want := range []string{"Attendee", "Standard", "Test Edition", "/events/" + event.Slug} {
		if !strings.Contains(msg.Body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
	if !msg.HTML {
		t.Fatal("message must be HTML")
	}
}

// ── badges.send_email ────────────────────────────────────────────────────

// seedBadge gives a badge to the holder of a confirmed ticket.
func seedBadge(t *testing.T, w *testseed.World) jobs.SendBadgeEmailArgs {
	t.Helper()
	reg := w.Registration(w.Ticket(w.Edition(w.Event()), 1000, nil), uuid.New(), models.RegistrationStatusConfirmed)
	emission, err := w.Badges.EmitForConfirmedRegistration(context.Background(), reg.ID)
	if err != nil {
		t.Fatalf("emit badge: %v", err)
	}
	return jobs.SendBadgeEmailArgs{EmissionID: emission.ID, RegistrationID: reg.ID}
}

func badgeEmailed(w *testseed.World) bool {
	return testseed.Read[bool](w, "SELECT email_sent_at IS NOT NULL FROM badge_emissions")
}

func TestSendBadgeEmail_SendsAndMarks(t *testing.T) {
	w := testseed.New(t)
	args := seedBadge(t, w)
	sender, sent := newSender(t)

	// The second run is a retry: the email goes out once.
	for range 2 {
		err := w.Work(sender, args)
		if err != nil {
			t.Fatalf("Work: %v", err)
		}
	}
	to := testseed.Read[string](w, "SELECT attendee_email FROM registrations")
	if got := sent.Values(); len(got) != 1 || got[0].To[0] != to {
		t.Fatalf("want one email to the attendee, got %+v", got)
	}
	if !badgeEmailed(w) {
		t.Fatal("the emission isn't marked as emailed")
	}
}
