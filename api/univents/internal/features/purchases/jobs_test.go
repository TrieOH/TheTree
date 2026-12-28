package purchases_test

import (
	"context"
	"strings"
	"testing"
	"uuid"

	"univents/gen/db"
	"univents/internal/features/purchases"
	"univents/internal/testsetup"
	"univents/models"
)

func operations(w *testsetup.World) *purchases.Operations {
	return purchases.New(purchases.Deps{DB: w.DB, Email: w.Mail, Changes: w.Changes, AppURL: testsetup.AppURL})
}

func expire(t *testing.T, w *testsetup.World, purchaseID uuid.UUID) {
	t.Helper()
	err := operations(w).Expire(context.Background(), models.PurchaseExpiry{PurchaseID: purchaseID})
	if err != nil {
		t.Fatalf("expire: %v", err)
	}
}

// TestExpire_PendingExpires pins the expiry path: purchase → expired,
// materialized rows flipped (registrations/product_purchases → expired),
// stock freed, notifications fired.
func TestExpire_PendingExpires(t *testing.T) {
	w := testsetup.New(t)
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
	avail, err := purchases.Availability(context.Background(), w.DB, order.Purchase.EditionID)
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
	first := testsetup.New(t)
	order := first.Order(first.Store(), models.PurchaseStatusPending)
	approved := false
	w := first.Hook(func(sql string) error {
		if !approved && testsetup.IsQuery(sql, "UpdatePurchaseStatusIf") {
			approved = true
			first.Exec("UPDATE purchases SET status = 'approved' WHERE id = $1", order.Purchase.ID)
			first.Exec("UPDATE registrations SET status = 'confirmed' WHERE id = $1", order.Registration.ID)
		}
		return nil
	})

	expire(t, w, order.Purchase.ID)
	wantApproved(t, w, order)
}

func wantApproved(t *testing.T, w *testsetup.World, order testsetup.Order) {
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
	w := testsetup.New(t)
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

// seedGift gives a confirmed ticket to an address without an account.
func seedGift(w *testsetup.World) (*models.Event, *models.Registration) {
	event := w.Event(func(in *db.CreateEventParams) { in.FullName = "Gift Email Test Event" })
	return event, w.Gift(w.Ticket(w.Edition(event), 1000, new(10)), "friend@example.com", models.RegistrationStatusConfirmed)
}

// TestSendGiftEmail_SendsToAccountlessRecipient pins the gifted-ticket
// email: a confirmed email-only registration gets the claim instructions at
// the recipient's address, naming the event/edition and linking the event
// page (whose my-ticket read performs the lazy claim).
func TestSendGiftEmail_SendsToAccountlessRecipient(t *testing.T) {
	w := testsetup.New(t)
	event, reg := seedGift(w)

	err := operations(w).SendGiftEmail(context.Background(), models.GiftEmail{RegistrationID: reg.ID})
	if err != nil {
		t.Fatalf("Work: %v", err)
	}

	msgs := w.Sent()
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
