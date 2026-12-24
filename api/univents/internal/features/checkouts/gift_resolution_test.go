package checkouts_test

import (
	"context"
	"errors"
	"testing"
	"univents/errs"
	"univents/internal/jobs"
	"univents/internal/testseed"
	"uuid"

	"net/http"
	"univents/models"
)

// giftRegistration loads the registration materialized for a checkout's
// first ticket line.
func giftRegistration(t *testing.T, fs *seams, res *models.CheckoutResultView) *models.Registration {
	t.Helper()
	items, err := fs.DB.ListPurchaseItemsByPurchase(context.Background(), res.PurchaseID)
	if err != nil {
		t.Fatalf("load items: %v", err)
	}
	if len(items) == 0 || items[0].RegistrationID == nil {
		t.Fatal("checkout did not materialize a registration")
	}
	reg, err := fs.DB.GetRegistrationByID(context.Background(), *items[0].RegistrationID)
	if err != nil {
		t.Fatalf("load registration: %v", err)
	}
	return reg
}

// TestCheckout_GiftEmailOnlyUnknownAccount pins the email-only gift: a
// recipient with no IdentityX account is materialized with a nil
// attendee_user_id (the ticket is claimable after they create an account)
// and the email is normalized (trim + lowercase) at checkout.
func TestCheckout_GiftEmailOnlyUnknownAccount(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{Email: "Friend@Example.com ", Name: "John Doe"}),
	))
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}

	reg := giftRegistration(t, fs, res)
	if reg.AttendeeUserID != nil {
		t.Fatalf("attendee_user_id = %v, want nil (no account yet)", *reg.AttendeeUserID)
	}
	if reg.AttendeeEmail != "friend@example.com" {
		t.Fatalf("attendee_email = %q, want normalized friend@example.com", reg.AttendeeEmail)
	}
}

// TestCheckout_GiftEmailOnlyExistingAccount pins the tie: an email-only
// attendee whose email already has an account is bound to that actor id at
// checkout (the gift is never left unclaimed for an existing user).
func TestCheckout_GiftEmailOnlyExistingAccount(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	recipientID := uuid.New()
	fs.Account("buyer@example.com", buyerID)
	fs.Account("friend@example.com", recipientID)

	res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"}),
	))
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}

	reg := giftRegistration(t, fs, res)
	if reg.AttendeeUserID == nil || *reg.AttendeeUserID != recipientID {
		t.Fatalf("attendee_user_id = %v, want the resolved account %s", reg.AttendeeUserID, recipientID)
	}
}

// TestCheckout_GiftIdEmailMismatch400 pins the id+email consistency check:
// an attendee whose user_id does not belong to the email is rejected 400
// (the pair cannot both be true).
func TestCheckout_GiftIdEmailMismatch400(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	accountID := uuid.New()
	wrongID := new(uuid.New())
	fs.Account("buyer@example.com", buyerID)
	fs.Account("friend@example.com", accountID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{UserID: wrongID, Email: "friend@example.com", Name: "John Doe"}),
	))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST (user_id does not match the email)", err)
	}
}

// TestCheckout_GiftIdWithoutAccountEmail400 pins the id+email consistency
// check's other side: a user_id claimed for an email that has no account at
// all is inconsistent — the email cannot belong to the claimed user.
func TestCheckout_GiftIdWithoutAccountEmail400(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{UserID: new(uuid.New()), Email: "nobody@example.com", Name: "John Doe"}),
	))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST (email has no account)", err)
	}
}

// TestCheckout_GiftTwoEmailOnlySameAddress400 pins the cart dedup for
// accountless recipients: two lines for the same email are one person.
func TestCheckout_GiftTwoEmailOnlySameAddress400(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"}),
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"}),
	))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST (one ticket per person)", err)
	}
}

// TestCheckout_GiftResolvedAndExplicitSamePerson400 pins the post-resolution
// dedup: an email-only line that resolves to an account collides with an
// explicit id line for the same person.
func TestCheckout_GiftResolvedAndExplicitSamePerson400(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	recipientID := uuid.New()
	fs.Account("buyer@example.com", buyerID)
	fs.Account("friend@example.com", recipientID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{UserID: &recipientID, Email: "friend@example.com", Name: "John Doe"}),
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"}),
	))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST (resolved to the same person)", err)
	}
}

// TestCheckout_GiftEmailOnlyHolderBlocks409 pins the one-ticket-per-person
// rule for accountless recipients: a second email-only gift to an address
// that already holds an active registration is 409, whether the first gift
// is pending or confirmed.
func TestCheckout_GiftEmailOnlyHolderBlocks409(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	// First gift: email-only reservation (paid path stays pending).
	res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"}),
	))
	if err != nil {
		t.Fatalf("first gift: %v", err)
	}
	_ = res

	// A second purchaser gifting to the same address → 409 (the email-only
	// slot is held), not a duplicate registration.
	otherBuyerID := uuid.New()
	fs.Account("buyer2@example.com", otherBuyerID)
	_, err = ops.CreateEditionCheckout(context.Background(), testseed.Person(otherBuyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"}),
	))
	if err == nil || statusOf(err) != http.StatusConflict {
		t.Fatalf("second gift: err = %v, want CONFLICT (one ticket per person)", err)
	}
}

// TestCheckout_FreeTicketGift400 pins that free tickets can't be gifted
// (TRI-183): a free ticket line for anyone but the purchaser is a 400,
// whether the recipient has an account or not, and nothing is created.
func TestCheckout_FreeTicketGift400(t *testing.T) {
	for _, hasAccount := range []bool{false, true} {
		ops, fs := newOps(t, pixFn)
		fx := fs.Store()
		buyerID := uuid.New()
		fs.Account("buyer@example.com", buyerID)
		if hasAccount {
			fs.Account("friend@example.com", uuid.New())
		}
		freeTicket := fs.Ticket(fx.Edition, 0, new(1))

		_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
			ticketLine(freeTicket.ID, &models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"}),
		))
		if !errors.Is(err, errs.ErrFreeTicketGift) || statusOf(err) != http.StatusBadRequest {
			t.Fatalf("err = %v (account: %v), want 400 free-ticket-gift", err, hasAccount)
		}
		if n := fs.emittedCount(); n != 0 {
			t.Fatalf("badge emits = %d, want 0 (nothing created)", n)
		}
	}
}

// TestCheckout_FreeTicketWithPaidGift pins that the free rule is per line:
// a free ticket for yourself and a paid ticket for a friend in one cart
// is fine.
func TestCheckout_FreeTicketWithPaidGift(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID, friendID := uuid.New(), uuid.New()
	fs.Account("buyer@example.com", buyerID)
	fs.Account("friend@example.com", friendID)
	freeTicket := fs.Ticket(fx.Edition, 0, new(1))

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(freeTicket.ID, &models.CheckoutAttendee{Email: "buyer@example.com", Name: "Jane Doe"}),
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"}),
	))
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
}

// TestCheckout_OwnEmailIsSelfDespiteDuplicateAccount pins TRI-182: a line
// with the purchaser's own email is theirs, even when IdentityX holds a
// second account with that email and GetByEmail returns the other one.
func TestCheckout_OwnEmailIsSelfDespiteDuplicateAccount(t *testing.T) {
	for _, free := range []bool{false, true} {
		ops, fs := newOps(t, pixFn)
		fx := fs.Store()
		googleID, passwordID := uuid.New(), uuid.New()
		fs.Account("caio@example.com", googleID)
		fs.UnverifiedAccount("caio@example.com", passwordID) // GetByEmail now answers this one

		ticketID := fx.Ticket.ID
		if free {
			ticketID = fs.Ticket(fx.Edition, 0, new(1)).ID
		}
		res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(googleID), fx.Edition.ID, pixInput(
			ticketLine(ticketID, &models.CheckoutAttendee{Email: " Caio@Example.com ", Name: "Caio"}),
		))
		if err != nil {
			t.Fatalf("Checkout (free: %v): %v", free, err)
		}
		reg := giftRegistration(t, fs, res)
		if reg.AttendeeUserID == nil || *reg.AttendeeUserID != googleID {
			t.Fatalf("attendee_user_id = %v (free: %v), want the purchaser %s", reg.AttendeeUserID, free, googleID)
		}
		if n := len(testseed.Enqueued[jobs.SendGiftEmailArgs](fs.World)); n != 0 {
			t.Fatalf("gift emails = %d, want 0 (not a gift)", n)
		}
	}
}

// TestCheckout_OwnEmailWithOtherUserID400 pins that the purchaser's email
// can't be paired with someone else's user_id.
func TestCheckout_OwnEmailWithOtherUserID400(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID, otherID := uuid.New(), new(uuid.New())
	fs.Account("buyer@example.com", buyerID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{UserID: otherID, Email: "buyer@example.com", Name: "Jane Doe"}),
	))
	if !errors.Is(err, errs.ErrAttendeeUserMismatch) {
		t.Fatalf("err = %v, want attendee-user-mismatch", err)
	}
}

// TestCheckout_GiftToUnverifiedAccountStaysEmailOnly pins that an account
// that never verified its email doesn't receive the gift: anyone can sign up
// with someone else's address. With or without the account's id sent, the
// gift stays email-only until the address is verified.
func TestCheckout_GiftToUnverifiedAccountStaysEmailOnly(t *testing.T) {
	for _, sendID := range []bool{false, true} {
		ops, fs := newOps(t, pixFn)
		fx := fs.Store()
		buyerID, squatterID := uuid.New(), uuid.New()
		fs.Account("buyer@example.com", buyerID)
		fs.UnverifiedAccount("friend@example.com", squatterID)

		attendee := &models.CheckoutAttendee{Email: "friend@example.com", Name: "John Doe"}
		if sendID {
			attendee.UserID = &squatterID
		}
		res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(ticketLine(fx.Ticket.ID, attendee)))
		if err != nil {
			t.Fatalf("Checkout (id sent: %v): %v", sendID, err)
		}
		reg := giftRegistration(t, fs, res)
		if reg.AttendeeUserID != nil {
			t.Fatalf("attendee_user_id = %v (id sent: %v), want nil: the account isn't verified", reg.AttendeeUserID, sendID)
		}
	}
}

// TestCheckout_UnverifiedPurchaserKeepsOwnTicket pins the exemption: the
// purchaser's own ticket is tied to them even before they verify.
func TestCheckout_UnverifiedPurchaserKeepsOwnTicket(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	fs.UnverifiedAccount("buyer@example.com", buyerID)

	res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(ticketLine(fx.Ticket.ID, selfAttendee(buyerID))))
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	reg := giftRegistration(t, fs, res)
	if reg.AttendeeUserID == nil || *reg.AttendeeUserID != buyerID {
		t.Fatalf("attendee_user_id = %v, want the purchaser %s", reg.AttendeeUserID, buyerID)
	}
}
