package checkouts_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"net/http"

	"univents/errs"
	"univents/internal/testseed"
	"univents/models"

	"sdk/payssage"
)

// TestCheckout_HappyPathPix pins the full money path: a pix checkout
// materializes the pending purchase (rows pending, expiry job scheduled,
// ws token issued in-tx), creates the intent, stores intent id + QR, and
// never self-approves (D3).
func TestCheckout_HappyPathPix(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	purchaserID := uuid.New()
	fs.Account("buyer@example.com", purchaserID)

	res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(purchaserID), fx.Edition.ID,
		pixInput(ticketLine(fx.Ticket.ID, selfAttendee(purchaserID)), productLine(fx.Variant.ID, 2)))
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	assertPixReservation(t, fs, purchaserID, res)
}

// assertPixReservation checks every side effect of a successful pix
// checkout: response shape, persisted purchase (pending +
// intent), materialized pending rows, expiry job + ws token, and the stock
// notification. Extracted so the happy-path test stays under the cyclomatic
// budget.
func assertPixReservation(t *testing.T, fs *seams, purchaserID uuid.UUID, res *models.CheckoutResultView) {
	t.Helper()
	assertPixReservationShape(t, fs, purchaserID, res)
	assertPersistedPix(t, fs, res)
}

// assertPersistedPix checks the persisted purchase row: pending, intent
// stored.
func assertPersistedPix(t *testing.T, fs *seams, res *models.CheckoutResultView) {
	t.Helper()
	persisted, err := fs.DB.GetPurchaseByID(context.Background(), res.PurchaseID)
	if err != nil {
		t.Fatalf("load purchase: %v", err)
	}
	if persisted.Status != models.PurchaseStatusPending {
		t.Fatalf("persisted = %+v, want pending", persisted)
	}
	if persisted.PayssageIntentID == nil || *persisted.PayssageIntentID != *res.PayssageIntentID {
		t.Fatalf("persisted intent id = %v, want %v", persisted.PayssageIntentID, res.PayssageIntentID)
	}
}

func assertPixReservationShape(t *testing.T, fs *seams, purchaserID uuid.UUID, res *models.CheckoutResultView) {
	t.Helper()
	if res.Status != models.PurchaseStatusPending {
		t.Fatalf("status = %s, want pending (never self-approve, D3)", res.Status)
	}
	if res.TotalCents != 1000+2*5000 {
		t.Fatalf("total = %d, want 11000 (server-computed prices)", res.TotalCents)
	}
	if res.PayssageIntentID == nil {
		t.Fatal("intent_id missing")
	}
	if res.QRCode == nil || *res.QRCode == "" {
		t.Fatal("qr_code missing for pix")
	}
	if res.QRCodeBase64 == nil {
		t.Fatal("qr_code_base64 missing for pix")
	}
	if res.WsToken == "" {
		t.Fatal("ws_token missing")
	}
	if res.Items == nil || len(res.Items) != 2 {
		t.Fatalf("items = %+v, want 2 lines", res.Items)
	}

	assertPersistedPix(t, fs, res)

	// Materialized rows pending.
	items, err := fs.DB.ListPurchaseItemsByPurchase(context.Background(), res.PurchaseID)
	if err != nil {
		t.Fatalf("load items: %v", err)
	}
	if items[0].RegistrationID == nil || items[1].ProductPurchaseID == nil {
		t.Fatalf("materialization links missing: %+v", items)
	}
	reg, err := fs.DB.GetRegistrationByID(context.Background(), *items[0].RegistrationID)
	if err != nil {
		t.Fatalf("load registration: %v", err)
	}
	if reg.Status != models.RegistrationStatusPending || *reg.AttendeeUserID != purchaserID {
		t.Fatalf("registration = %+v, want pending for the purchaser", reg)
	}

	// Expiry job scheduled (10:01) + ws token issued in-tx.
	if got := fs.expiries(); got != 1 {
		t.Fatalf("jobs enqueued = %d, want 1", got)
	}
	if got := fs.issuedCount(); got != 1 {
		t.Fatalf("ws tokens issued = %d, want 1", got)
	}

	// Notify: the reservation stock delta fired.
	if got := len(fs.Published()); got != 1 {
		t.Fatalf("notifications = %d, want 1 (stock delta)", got)
	}
}

// TestCheckout_CardStaysPending pins D3 for cards: the synchronous charge
// returns a succeeded intent, but the purchase stays pending — only the
// webhook confirms.
func TestCheckout_CardStaysPending(t *testing.T) {
	ops, fs := newOps(t, func(_ uuid.UUID, req payssage.CreateIntentRequest) (*payssage.Intent, error) {
		if req.CheckoutProviderData["payment_method_id"] != "visa" {
			t.Errorf("provider payment_method_id = %v, want visa", req.CheckoutProviderData["payment_method_id"])
		}
		if req.CheckoutProviderData["token"] != "mp-token-1" {
			t.Errorf("provider token = %v, want mp-token-1", req.CheckoutProviderData["token"])
		}
		if req.CheckoutProviderData["installments"] != 1 {
			t.Errorf("provider installments = %v, want default 1", req.CheckoutProviderData["installments"])
		}
		// The intent must carry the real product lines so the provider's
		// payment screen/risk engine see what's being paid for — a nameless
		// item ("Produto sem nome") reads as a high-risk payment.
		additional, ok := req.CheckoutProviderData["additional_info"].(map[string]any)
		if !ok {
			t.Fatal("provider additional_info missing from checkout_provider_data")
		}
		items, ok := additional["items"].([]map[string]any)
		if !ok || len(items) == 0 {
			t.Fatalf("additional_info.items = %T %v, want at least one item", additional["items"], additional["items"])
		}
		if items[0]["title"] != "Standard" {
			t.Errorf("additional_info.items[0].title = %v, want the ticket type name", items[0]["title"])
		}
		if items[0]["quantity"] != 1 {
			t.Errorf("additional_info.items[0].quantity = %v, want 1", items[0]["quantity"])
		}
		return cardIntent(), nil
	})
	fx := fs.Store()

	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)
	in := pixInput(ticketLine(fx.Ticket.ID, selfAttendee(buyerID)))
	in.PaymentMethod = new(models.CheckoutPaymentMethodCreditCard)
	token := new("mp-token-1")
	methodID := new("visa")
	in.CardToken = token
	in.PaymentMethodID = methodID

	res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, in)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if res.Status != models.PurchaseStatusPending {
		t.Fatalf("status = %s, want pending even though the card succeeded (D3)", res.Status)
	}
	if res.QRCode != nil {
		t.Fatalf("qr_code = %v, want nil for cards", res.QRCode)
	}
}

// TestCheckout_FreeOrderConfirmsImmediately pins the free path: total 0 →
// approved purchase, materialized rows confirmed (+ badge emit), no intent,
// no expiry job.
func TestCheckout_FreeOrderConfirmsImmediately(t *testing.T) {
	ops, fs := newOps(t, func(_ uuid.UUID, _ payssage.CreateIntentRequest) (*payssage.Intent, error) {
		return nil, errors.New("payssage must not be called for free orders")
	})
	fx := fs.Store()
	purchaserID := uuid.New()
	fs.Account("buyer@example.com", purchaserID)

	// A free ticket type: price 0, capacity 1.
	freeTicket := fs.Ticket(fx.Edition, 0, new(1))

	res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(purchaserID), fx.Edition.ID,
		pixInput(ticketLine(freeTicket.ID, selfAttendee(purchaserID))))
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}

	if res.Status != models.PurchaseStatusApproved {
		t.Fatalf("status = %s, want approved (free order confirms immediately)", res.Status)
	}
	if res.PayssageIntentID != nil {
		t.Fatalf("intent_id = %v, want nil for free orders", res.PayssageIntentID)
	}

	items, err := fs.DB.ListPurchaseItemsByPurchase(context.Background(), res.PurchaseID)
	if err != nil {
		t.Fatalf("load items: %v", err)
	}
	reg, err := fs.DB.GetRegistrationByID(context.Background(), *items[0].RegistrationID)
	if err != nil {
		t.Fatalf("load registration: %v", err)
	}
	if reg.Status != models.RegistrationStatusConfirmed {
		t.Fatalf("registration = %s, want confirmed", reg.Status)
	}

	if got := fs.emittedCount(); got != 1 {
		t.Fatalf("badge emissions = %d, want 1", got)
	}
	if got := fs.expiries(); got != 0 {
		t.Fatalf("jobs enqueued = %d, want 0 (no expiry job for free orders)", got)
	}
}

// TestCheckout_OutOfStock409 pins availability: buying more than the
// remaining stock 409s listing the unavailable item.
func TestCheckout_OutOfStock409(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	purchaserID := uuid.New()

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(purchaserID), fx.Edition.ID,
		pixInput(productLine(fx.Variant.ID, 6))) // stock = 5
	if err == nil || statusOf(err) != http.StatusConflict {
		t.Fatalf("err = %v, want CONFLICT", err)
	}
}

// TestCheckout_UnknownItem400 pins the item-list validation contract:
// unknown item ids are 400 (the cart is wrong), not 404.
func TestCheckout_UnknownItem400(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID,
		pixInput(ticketLine(uuid.New(), selfAttendee(buyerID))))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST", err)
	}
}

// TestCheckout_ItemNotInEdition400 pins edition scoping on item ids.
func TestCheckout_ItemNotInEdition400(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	other := fs.Store()
	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID,
		pixInput(ticketLine(other.Ticket.ID, selfAttendee(buyerID))))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST", err)
	}
}

// TestCheckout_MissingPaymentConfig400 pins the gate: an event without a
// connected seller + public key cannot take payments.
func TestCheckout_MissingPaymentConfig400(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	_, err := fs.DB.ClearEventPaymentsConfig(context.Background(), fx.Event.ID)
	if err != nil {
		t.Fatalf("clear payments config: %v", err)
	}
	_, err = ops.CreateEditionCheckout(context.Background(), testseed.Person(uuid.New()), fx.Edition.ID,
		pixInput(productLine(fx.Variant.ID, 1)))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST", err)
	}
}

// TestCheckout_DraftEdition400 pins the published gate.
func TestCheckout_DraftEdition400(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	draft := fs.Draft(fx.Event, testseed.Ending(time.Now().Add(240*time.Hour)))
	variant := fs.Variant(draft, 5000, new(5))
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(uuid.New()), draft.ID,
		pixInput(productLine(variant.ID, 1)))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST", err)
	}
}

// TestCheckout_TicketValidation400 pins the ticket line contract:
// quantity must be 1 and an attendee is required.
func TestCheckout_TicketValidation400(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()

	// quantity 2 on a ticket line.
	badQty := ticketLine(fx.Ticket.ID, selfAttendee(uuid.New()))
	badQty.Quantity = 2
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(uuid.New()), fx.Edition.ID, pixInput(badQty))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("qty=2: err = %v, want BAD_REQUEST", err)
	}

	// missing attendee.
	noAttendee := ticketLine(fx.Ticket.ID, nil)
	_, err = ops.CreateEditionCheckout(context.Background(), testseed.Person(uuid.New()), fx.Edition.ID, pixInput(noAttendee))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("no attendee: err = %v, want BAD_REQUEST", err)
	}
}

// TestCheckout_ProgramLine400 pins that programs aren't sold (TRI-185): a
// program line is an invalid item type, even next to a ticket.
func TestCheckout_ProgramLine400(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	occurrence := fs.Occurrence(fs.Program(fx.Edition, models.ProgramKindActivity), new(3))
	purchaserID := uuid.New()
	fs.Account("buyer@example.com", purchaserID)
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(purchaserID), fx.Edition.ID,
		pixInput(ticketLine(fx.Ticket.ID, selfAttendee(purchaserID)), programLine(occurrence.ID)))
	if !errors.Is(err, errs.ErrInvalidItemType) || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want 400 invalid-item-type", err)
	}
}

// TestCheckout_DuplicateProduct400 pins one line per product item.
func TestCheckout_DuplicateProduct400(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(uuid.New()), fx.Edition.ID,
		pixInput(productLine(fx.Variant.ID, 1), productLine(fx.Variant.ID, 1)))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST", err)
	}
}

// TestCheckout_SecondPending409 pins the partial unique index: a second
// checkout while a pending purchase exists for the same user+edition 409s.
func TestCheckout_SecondPending409(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	purchaserID := uuid.New()
	fs.Account("buyer@example.com", purchaserID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(purchaserID), fx.Edition.ID,
		pixInput(ticketLine(fx.Ticket.ID, selfAttendee(purchaserID))))
	if err != nil {
		t.Fatalf("first checkout: %v", err)
	}

	_, err = ops.CreateEditionCheckout(context.Background(), testseed.Person(purchaserID), fx.Edition.ID,
		pixInput(productLine(fx.Variant.ID, 1)))
	if err == nil || statusOf(err) != http.StatusConflict {
		t.Fatalf("second checkout: err = %v, want CONFLICT", err)
	}
}

// TestCheckout_IntentFailureReverts pins the revert path: a failed intent
// creation (rejected card) flips the committed purchase to cancelled,
// materialized rows to cancelled, notifies (stock freed), and returns the
// payment error so the buyer can retry immediately.
func TestCheckout_IntentFailureReverts(t *testing.T) {
	calls := 0
	ops, fs := newOps(t, func(_ uuid.UUID, _ payssage.CreateIntentRequest) (*payssage.Intent, error) {
		calls++
		if calls == 1 {
			return nil, &payssage.APIError{StatusCode: 400, Message: "card rejected"}
		}
		return pixIntent(), nil
	})
	fx := fs.Store()
	purchaserID := uuid.New()
	fs.Account("buyer@example.com", purchaserID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(purchaserID), fx.Edition.ID,
		pixInput(ticketLine(fx.Ticket.ID, selfAttendee(purchaserID))))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST (payment failed)", err)
	}
	if statusOf(err) != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", statusOf(err))
	}

	// The reservation is gone — the buyer can retry immediately. Find the
	// purchase via the purchaser (Checkout returns nil on error).
	list, err := fs.DB.ListPurchasesByPurchaser(context.Background(), purchaserID)
	if err != nil || len(list) != 1 {
		t.Fatalf("purchases for %s = %d (err %v), want 1", purchaserID, len(list), err)
	}
	if list[0].Status != models.PurchaseStatusCancelled {
		t.Fatalf("persisted status = %s, want cancelled (reverted)", list[0].Status)
	}

	// And a retry succeeds (no pending-409).
	_, err = ops.CreateEditionCheckout(context.Background(), testseed.Person(purchaserID), fx.Edition.ID,
		pixInput(ticketLine(fx.Ticket.ID, selfAttendee(purchaserID))))
	if err != nil {
		t.Fatalf("retry after revert: %v", err)
	}
}

// TestCheckout_AttachFailureCancelsIntent pins the Tx-2 failure safety net:
// when storing the intent id back fails, the intent is best-effort
// cancelled and the error surfaces.
func TestCheckout_AttachFailureCancelsIntent(t *testing.T) {
	broken := false
	ops, fs := opsOn(t, testseed.New(t).Hook(func(sql string) error {
		if broken && testseed.IsQuery(sql, "AttachIntentToPurchase") {
			return errors.New("connection lost")
		}
		return nil
	}), pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	broken = true
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID,
		pixInput(ticketLine(fx.Ticket.ID, selfAttendee(buyerID))))
	if err == nil {
		t.Fatal("Checkout: err = nil, want the failure to store the intent")
	}
	if got := fs.cancelCount(); got != 1 {
		t.Fatalf("CancelIntent calls = %d, want 1", got)
	}

	// A successful attach never cancels the intent.
	broken = false
	otherID := uuid.New()
	fs.Account("other@example.com", otherID)
	res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(otherID), fx.Edition.ID,
		pixInput(productLine(fx.Variant.ID, 1)))
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if res.PayssageIntentID == nil {
		t.Fatal("intent_id missing")
	}
	if got := fs.cancelCount(); got != 1 {
		t.Fatalf("CancelIntent calls = %d, want none on the happy path", got-1)
	}
}

// TestCheckout_TwoTicketsForSelf400 pins the one-ticket-per-person cart
// rule: two ticket lines for the same attendee (e.g. two tickets for
// yourself) are rejected with 400 before anything is reserved.
func TestCheckout_TwoTicketsForSelf400(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	buyerID := uuid.New()

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, selfAttendee(buyerID)),
		ticketLine(fx.Ticket.ID, selfAttendee(buyerID)),
	))
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v, want BAD_REQUEST (one ticket per person)", err)
	}

	// Nothing was reserved.
	list, err := fs.DB.ListPurchasesByPurchaser(context.Background(), buyerID)
	if err != nil || len(list) != 0 {
		t.Fatalf("purchases for %s = %d (err %v), want 0", buyerID, len(list), err)
	}
}

// TestCheckout_AlreadyHoldsTicket409 pins the one-ticket-per-person rule
// across purchases: an attendee who already holds a confirmed registration
// cannot be ticketed again — neither for themselves nor as a gifted
// recipient.
func TestCheckout_AlreadyHoldsTicket409(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	fs.Account("buyer@example.com", buyerID)

	// Free order: approved + confirmed registration for the buyer.
	freeTicket := fs.Ticket(fx.Edition, 0, new(1))
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID,
		pixInput(ticketLine(freeTicket.ID, selfAttendee(buyerID))))
	if err != nil {
		t.Fatalf("free checkout: %v", err)
	}

	// Buying a paid ticket for themselves → 409 (they already hold one).
	_, err = ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID,
		pixInput(ticketLine(fx.Ticket.ID, selfAttendee(buyerID))))
	if err == nil || statusOf(err) != http.StatusConflict {
		t.Fatalf("self re-buy: err = %v, want CONFLICT", err)
	}

	// Gifting a ticket to someone who already holds one → 409 too (one
	// ticket per person, regardless of who pays).
	gifterID := uuid.New()
	_, err = ops.CreateEditionCheckout(context.Background(), testseed.Person(gifterID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{UserID: &buyerID, Email: "buyer@example.com", Name: "Jane Doe"}),
	))
	if err == nil || statusOf(err) != http.StatusConflict {
		t.Fatalf("gift to holder: err = %v, want CONFLICT", err)
	}
}

// TestCheckout_PendingReservationBlocks409 pins that a pending (unpaid)
// reservation also holds the slot: another purchaser gifting a ticket to an
// attendee whose registration is still pending gets 409 until it expires or
// cancels.
func TestCheckout_PendingReservationBlocks409(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	holderID := uuid.New()
	fs.Account("buyer@example.com", holderID)
	fs.Account("holder@example.com", holderID)

	// The holder reserves a paid ticket (pending registration).
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(holderID), fx.Edition.ID,
		pixInput(ticketLine(fx.Ticket.ID, selfAttendee(holderID))))
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}

	// Another purchaser cannot gift the holder a second ticket.
	gifterID := uuid.New()
	_, err = ops.CreateEditionCheckout(context.Background(), testseed.Person(gifterID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{UserID: &holderID, Email: "holder@example.com", Name: "Holder"}),
	))
	if err == nil || statusOf(err) != http.StatusConflict {
		t.Fatalf("gift to pending holder: err = %v, want CONFLICT", err)
	}
}

// TestCheckout_Gifting_TwoTicketsSameType pins the one-line-per-person
// model: two ticket lines for the same ticket type create two registrations
// (one per attendee), each linked from its own purchase_items row.
func TestCheckout_Gifting_TwoTicketsSameType(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	buyerID := uuid.New()
	recipientID := uuid.New()
	fs.Account("buyer@example.com", buyerID)
	fs.Account("friend@example.com", recipientID)

	res, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(fx.Ticket.ID, selfAttendee(buyerID)),
		ticketLine(fx.Ticket.ID, &models.CheckoutAttendee{UserID: &recipientID, Email: "friend@example.com", Name: "John Doe"}),
	))
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if res.TotalCents != 2000 {
		t.Fatalf("total = %d, want 2000 (2 tickets)", res.TotalCents)
	}

	items, err := fs.DB.ListPurchaseItemsByPurchase(context.Background(), res.PurchaseID)
	if err != nil {
		t.Fatalf("load items: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2 (one per ticket)", len(items))
	}
	if items[0].RegistrationID == nil || items[1].RegistrationID == nil {
		t.Fatal("both ticket lines must link a registration")
	}
	if *items[0].RegistrationID == *items[1].RegistrationID {
		t.Fatal("the two tickets must link distinct registrations")
	}

	reg1, err := fs.DB.GetRegistrationByID(context.Background(), *items[0].RegistrationID)
	if err != nil {
		t.Fatalf("load reg1: %v", err)
	}
	reg2, err := fs.DB.GetRegistrationByID(context.Background(), *items[1].RegistrationID)
	if err != nil {
		t.Fatalf("load reg2: %v", err)
	}
	if *reg1.AttendeeUserID != buyerID || *reg2.AttendeeUserID != recipientID {
		t.Fatalf("attendees = %s/%s, want buyer/recipient", *reg1.AttendeeUserID, *reg2.AttendeeUserID)
	}
}

// TestCheckout_SameTicketTypeTwoAttendeesLastUnit pins TRI-63: the cart's
// demand is summed per ticket type, so two attendee lines against the last
// unit are a 409, not an oversell.
func TestCheckout_SameTicketTypeTwoAttendeesLastUnit(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()
	lastUnit := fs.Ticket(fx.Edition, 1000, new(1))
	buyerID, friendID := uuid.New(), uuid.New()
	fs.Account("buyer@example.com", buyerID)
	fs.Account("friend@example.com", friendID)

	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerID), fx.Edition.ID, pixInput(
		ticketLine(lastUnit.ID, selfAttendee(buyerID)),
		ticketLine(lastUnit.ID, &models.CheckoutAttendee{UserID: &friendID, Email: "friend@example.com", Name: "Friend"}),
	))
	if statusOf(err) != http.StatusConflict {
		t.Fatalf("err = %v, want 409 (2 tickets against max_quantity 1)", err)
	}
}

// TestCheckout_Concurrency_LastUnit pins the row-lock guarantee: two
// simultaneous checkouts on the last unit of an item → exactly one
// succeeds, the other 409s (no oversell).
func TestCheckout_Concurrency_LastUnit(t *testing.T) {
	ops, fs := newOps(t, pixFn)
	fx := fs.Store()

	// One unit left: stock 5, first checkout takes 4.
	buyerA := uuid.New()
	_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyerA), fx.Edition.ID,
		pixInput(productLine(fx.Variant.ID, 4)))
	if err != nil {
		t.Fatalf("pre-checkout: %v", err)
	}

	// Two buyers race for the last unit.
	buyerB, buyerC := uuid.New(), uuid.New()
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, buyer := range []uuid.UUID{buyerB, buyerC} {
		wg.Add(1)
		go func(buyer uuid.UUID) {
			defer wg.Done()
			<-start
			_, err := ops.CreateEditionCheckout(context.Background(), testseed.Person(buyer), fx.Edition.ID,
				pixInput(productLine(fx.Variant.ID, 1)))
			results <- err
		}(buyer)
	}
	close(start)
	wg.Wait()
	close(results)

	var successes, conflicts int
	for err := range results {
		switch {
		case err == nil:
			successes++
		case statusOf(err) == http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successes/conflicts = %d/%d, want 1/1 (row locks, no oversell)", successes, conflicts)
	}
}
