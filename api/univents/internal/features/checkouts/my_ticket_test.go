package checkouts_test

import (
	"context"
	"testing"
	"uuid"

	"net/http"
	checkouts "univents/internal/features/checkouts"
	"univents/internal/testseed"
	"univents/models"
)

// checkoutConfirmedGift checks out a paid ticket for attendee and confirms
// it the way the webhook does on approval (free tickets can't be gifted).
func checkoutConfirmedGift(t *testing.T, fs *seams, ops *checkouts.Operations, editionID, ticketID, buyerID uuid.UUID, attendee *models.CheckoutAttendee) {
	t.Helper()
	ctx := context.Background()
	res, err := ops.CreateEditionCheckout(ctx, testseed.Person(buyerID), editionID, pixInput(ticketLine(ticketID, attendee)))
	if err != nil {
		t.Fatalf("gift checkout: %v", err)
	}
	reg := giftRegistration(t, fs, res)
	fs.Exec("UPDATE purchases SET status = 'approved' WHERE id = $1", res.PurchaseID)
	fs.Exec("UPDATE registrations SET status = 'confirmed' WHERE id = $1", reg.ID)
}

// TestMyTicket_ReturnsHeldTicket pins the read: a confirmed registration
// comes back with its ticket type so the front can compare prices.
func TestMyTicket_ReturnsHeldTicket(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	freeTicket := fs.Ticket(fx.Edition, 0, new(1))
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID,
		pixInput(ticketLine(freeTicket.ID, selfAttendee(buyerID))))
	if err != nil {
		t.Fatalf("free checkout: %v", err)
	}

	ticket, err := ops.GetEditionMyTicket(context.Background(), testseed.Person(buyerID), fx.Edition.ID)
	if err != nil {
		t.Fatalf("MyTicket: %v", err)
	}
	if ticket == nil {
		t.Fatal("ticket = nil, want the held ticket")
	}
	if ticket.Status != models.RegistrationStatusConfirmed {
		t.Fatalf("status = %s, want confirmed", ticket.Status)
	}
	if ticket.TicketType.ID != freeTicket.ID {
		t.Fatalf("ticket_type id = %s, want %s", ticket.TicketType.ID, freeTicket.ID)
	}
	if ticket.TicketType.PriceCents != 0 {
		t.Fatalf("ticket_type price = %d, want 0", ticket.TicketType.PriceCents)
	}
	if ticket.TicketType.Name != freeTicket.Name {
		t.Fatalf("ticket_type name = %s, want %s", ticket.TicketType.Name, freeTicket.Name)
	}
}

// TestMyTicket_PendingCountsAsHeld pins that an unpaid reservation is still
// a held ticket (the front must not offer a fresh buy while one is pending).
func TestMyTicket_PendingCountsAsHeld(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID,
		pixInput(ticketLine(fx.Ticket.ID, selfAttendee(buyerID))))
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	ticket, err := ops.GetEditionMyTicket(context.Background(), testseed.Person(buyerID), fx.Edition.ID)
	if err != nil {
		t.Fatalf("MyTicket: %v", err)
	}
	if ticket == nil {
		t.Fatal("ticket = nil, want the pending reservation")
	}
	if ticket.Status != models.RegistrationStatusPending {
		t.Fatalf("status = %s, want pending", ticket.Status)
	}
}

// TestMyTicket_GiftedTicketCounts pins that a ticket gifted to the caller
// (attendee != purchaser) is still their ticket — one per person, whoever
// paid.
func TestMyTicket_GiftedTicketCounts(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	recipientID := uuid.New()
	fs.Account("friend@example.com", recipientID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{UserID: &recipientID, Email: "friend@example.com", Name: "John Doe"}),
	))
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	// The recipient holds the ticket; the purchaser does not.
	ticket, err := ops.GetEditionMyTicket(context.Background(), testseed.Person(recipientID), fx.Edition.ID)
	if err != nil {
		t.Fatalf("MyTicket(recipient): %v", err)
	}
	if ticket == nil {
		t.Fatal("recipient ticket = nil, want the gifted ticket")
	}
	if ticket.TicketType.ID != fx.Ticket.ID {
		t.Fatalf("ticket_type id = %s, want %s", ticket.TicketType.ID, fx.Ticket.ID)
	}

	purchaserTicket, err := ops.GetEditionMyTicket(context.Background(), testseed.Person(buyerID), fx.Edition.ID)
	if err != nil {
		t.Fatalf("MyTicket(purchaser): %v", err)
	}
	if purchaserTicket != nil {
		t.Fatalf("purchaser ticket = %+v, want nil (they gifted, they don't hold)", purchaserTicket)
	}
}

// TestMyTicket_NoTicketIsNil pins the no-ticket contract: a caller who
// never bought returns nil (the front falls back to the normal buy flow).
func TestMyTicket_NoTicketIsNil(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()

	ticket, err := ops.GetEditionMyTicket(context.Background(), testseed.Person(uuid.New()), fx.Edition.ID)
	if err != nil {
		t.Fatalf("MyTicket: %v", err)
	}
	if ticket != nil {
		t.Fatalf("ticket = %+v, want nil", ticket)
	}
}

// TestMyTicket_UnknownEditionNotFound pins the 404: a garbage edition id is
// not "no ticket", it is an unknown resource.
func TestMyTicket_UnknownEditionNotFound(t *testing.T) {
	ops, _ := newOps(t, nil)
	_, err := ops.GetEditionMyTicket(context.Background(), testseed.Person(uuid.New()), uuid.New())
	if err == nil || statusOf(err) != http.StatusNotFound {
		t.Fatalf("err = %v, want NOT_FOUND", err)
	}
}

// TestMyTicket_ClaimsGiftByEmail pins the lazy gift claim: an accountless
// recipient who was gifted a (free, confirmed) ticket and then created an
// account — their email matches the email-only gift, so the my-ticket read
// ties the registration to their id and emits the badge that was deferred
// at confirmation.
func TestMyTicket_ClaimsGiftByEmail(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	recipientID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	checkoutConfirmedGift(t, fs, ops, fx.Edition.ID, fx.Ticket.ID, buyerID,
		&models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"})

	// The recipient created their account under the gifted email after the
	// gift — the claim matches by the account's own email.
	fs.Account("friend@example.com", recipientID)

	// The recipient created their account and loads the edition: my-ticket
	// claims the gift, emits the deferred badge, and returns the ticket.
	ticket, err := ops.GetEditionMyTicket(context.Background(), testseed.Person(recipientID), fx.Edition.ID)
	if err != nil {
		t.Fatalf("MyTicket(recipient): %v", err)
	}
	if ticket == nil || ticket.TicketType.ID != fx.Ticket.ID {
		t.Fatalf("ticket = %+v, want the gifted ticket", ticket)
	}
	if ticket.Status != models.RegistrationStatusConfirmed {
		t.Fatalf("status = %s, want confirmed", ticket.Status)
	}

	reg, err := fs.DB.GetRegistrationByID(context.Background(), ticket.RegistrationID)
	if err != nil {
		t.Fatalf("load registration: %v", err)
	}
	if reg.AttendeeUserID == nil || *reg.AttendeeUserID != recipientID {
		t.Fatalf("attendee_user_id = %v, want the recipient %s (claimed)", reg.AttendeeUserID, recipientID)
	}

	// The claim emitted the deferred badge (the paid checkout emits none).
	if got := fs.emittedCount(); got != 1 {
		t.Fatalf("badge emits = %d, want 1 (claim emit)", got)
	}
}

// TestMyTicket_ClaimIsIdempotent pins that a second my-ticket read does not
// re-claim or re-emit: once the registration carries the id, the read finds
// it directly and the claim path never runs again.
func TestMyTicket_ClaimIsIdempotent(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	recipientID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	checkoutConfirmedGift(t, fs, ops, fx.Edition.ID, fx.Ticket.ID, buyerID,
		&models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"})
	fs.Account("friend@example.com", recipientID)

	_, err := ops.GetEditionMyTicket(context.Background(), testseed.Person(recipientID), fx.Edition.ID)
	if err != nil {
		t.Fatalf("MyTicket (claim): %v", err)
	}
	before := fs.emittedCount()
	_, err = ops.GetEditionMyTicket(context.Background(), testseed.Person(recipientID), fx.Edition.ID)
	if err != nil {
		t.Fatalf("MyTicket (repeat): %v", err)
	}
	if after := fs.emittedCount(); after != before {
		t.Fatalf("badge emits = %d → %d, want no re-emit on repeat reads", before, after)
	}
}

// TestMyTicket_PendingGiftClaimsWithoutBadge pins that claiming an unpaid
// (pending) gift ties the id but does not emit — the badge arrives when the
// webhook confirms the payment (EmitForConfirmedRegistration handles the
// confirmed registration normally once the id is set).
func TestMyTicket_PendingGiftClaimsWithoutBadge(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	recipientID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	// Paid gift: stays pending (only the webhook confirms).
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"}),
	))
	if err != nil {
		t.Fatalf("gift checkout: %v", err)
	}
	fs.Account("friend@example.com", recipientID)

	ticket, err := ops.GetEditionMyTicket(context.Background(), testseed.Person(recipientID), fx.Edition.ID)
	if err != nil {
		t.Fatalf("MyTicket(recipient): %v", err)
	}
	if ticket == nil {
		t.Fatal("ticket = nil, want the claimed pending gift")
	}
	if ticket.Status != models.RegistrationStatusPending {
		t.Fatalf("status = %s, want pending", ticket.Status)
	}
	if got := fs.emittedCount(); got != 0 {
		t.Fatalf("badge emits = %d, want 0 (payment not confirmed yet)", got)
	}
}

// TestMyTicket_NoGiftIsNotClaimed pins that a ticketless caller with an
// account but no matching gift gets nil, and no registration is created or
// tied.
func TestMyTicket_NoGiftIsNotClaimed(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	bystanderID := uuid.New()
	fs.Account("bystander@example.com", bystanderID)

	ticket, err := ops.GetEditionMyTicket(context.Background(), testseed.Person(bystanderID), fx.Edition.ID)
	if err != nil {
		t.Fatalf("MyTicket: %v", err)
	}
	if ticket != nil {
		t.Fatalf("ticket = %+v, want nil (no gift to claim)", ticket)
	}
	if got := fs.emittedCount(); got != 0 {
		t.Fatalf("badge emits = %d, want 0", got)
	}
}
