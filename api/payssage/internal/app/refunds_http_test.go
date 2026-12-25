package app

import (
	"net/http"
	"slices"
	"sync"
	"testing"

	"payssage/internal/fakes/mercadopago"
	"payssage/internal/fakes/script"
	"payssage/internal/features/intents"
	"payssage/models"
)

// newOrder is a paid card order of R$ 50: two tickets and a shirt.
func (w *world) newOrder(s shop) models.Intent {
	w.t.Helper()
	body := newCard(s.seller, "order-1", "card-1")
	body["items"] = []object{
		{"item_id": "ticket", "name": "Ticket", "quantity": 2, "unit_price_cents": 2000},
		{"item_id": "shirt", "name": "Shirt", "quantity": 1, "unit_price_cents": 1000},
	}
	return w.checkout(s, body)
}

func (w *world) refund(intent models.Intent, body object) answer {
	w.t.Helper()
	return w.call("POST", "/intents/"+intent.ID.String()+"/refunds", body)
}

func TestItems(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	order := w.newOrder(s)
	if len(order.Items) != 2 || order.Items[0].Name != "Ticket" || *order.Items[0].ItemID != "ticket" {
		t.Fatalf("items = %+v, want the two that were sent", order.Items)
	}
	body := newCard(s.seller, "order-2", "card-2")
	body["items"] = []object{{"name": "Ticket", "quantity": 1, "unit_price_cents": 4999}}
	w.call("POST", "/wallets/"+s.wallet+"/intents", body).problem(http.StatusBadRequest, "validation")
}

func TestRefunds_ByItemByValueAndTheRest(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	order := w.newOrder(s)
	ticket := order.Items[0].ID

	var got models.Refund
	w.refund(order, object{"items": []object{{"item_id": ticket, "quantity": 1}}, "reason": "one friend can't come", "idempotency_key": "1"}).into(http.StatusCreated, &got)
	if got.Status != models.RefundStatusSucceeded || got.AmountCents != 2000 || got.FeeCents != 100 || got.Reason == "" {
		t.Errorf("refund = %+v, want R$ 20 with R$ 1 of our cut", got)
	}
	if got.RequestedByKind != "actor" || got.RequestedByID != w.owner.String() {
		t.Errorf("asked for by %s %s, want the owner", got.RequestedByKind, got.RequestedByID)
	}
	w.refund(order, object{"items": []object{{"item_id": ticket, "quantity": 2}}, "idempotency_key": "2"}).problem(http.StatusConflict, "refund-item")
	w.refund(order, object{"amount_cents": 3001, "idempotency_key": "3"}).problem(http.StatusConflict, "refund-too-much")
	w.refund(order, object{"amount_cents": 500, "idempotency_key": "4"}).is(http.StatusCreated)

	paid := w.intent(order.ID.String())
	if paid.Status != models.IntentStatusSucceeded || paid.RefundedCents != 2500 || paid.FeeRefundedCents != 125 || paid.Items[0].RefundedQuantity != 1 {
		t.Errorf("payment = %s, %d refunded, %d of the cut; want succeeded, 2500 and 125", paid.Status, paid.RefundedCents, paid.FeeRefundedCents)
	}

	w.refund(order, object{"idempotency_key": "5"}).into(http.StatusCreated, &got)
	if got.AmountCents != 2500 {
		t.Errorf("the rest = %d, want 2500", got.AmountCents)
	}
	w.receive()
	if paid = w.intent(order.ID.String()); paid.Status != models.IntentStatusRefunded || paid.RefundedCents != 5000 || paid.FeeRefundedCents != 250 {
		t.Errorf("payment = %s, %d refunded, %d of the cut; want refunded, 5000 and 250", paid.Status, paid.RefundedCents, paid.FeeRefundedCents)
	}
	events := w.app.events()
	slices.Sort(events)
	if want := []string{"payment.refunded", "payment.succeeded", "refund.succeeded", "refund.succeeded", "refund.succeeded"}; !slices.Equal(events, want) {
		t.Errorf("events = %v, want %v", events, want)
	}
}

// Asking twice pays once, with the same key or at the same time.
func TestRefunds_OnlyOnce(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	order := w.newOrder(s)
	var first, second models.Refund
	w.refund(order, object{"amount_cents": 1000, "idempotency_key": "1"}).into(http.StatusCreated, &first)
	w.refund(order, object{"amount_cents": 1000, "idempotency_key": "1"}).into(http.StatusCreated, &second)
	if first.ID != second.ID {
		t.Error("the same key made two refunds")
	}
	w.refund(order, object{"amount_cents": 1001, "idempotency_key": "1"}).problem(http.StatusConflict, "refund-key-reused")

	var wg sync.WaitGroup
	for _, key := range []string{"a", "b", "c", "d"} {
		wg.Go(func() { w.refund(order, object{"amount_cents": 3000, "idempotency_key": key}) })
	}
	wg.Wait()
	if got := w.intent(order.ID.String()).RefundedCents; got != 4000 {
		t.Errorf("refunded = %d, want 4000: only one of the four fits", got)
	}
}

// Nobody knows if it happened: the refund stays pending, blocks others, and
// is asked for again under the same key.
func TestRefunds_UnknownOutcome(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	order := w.newOrder(s)
	w.receive()
	w.mp.Fail(mercadopago.OpRefund, script.Failure{Status: http.StatusTooManyRequests})
	var got models.Refund
	w.refund(order, object{"amount_cents": 1000, "idempotency_key": "1"}).into(http.StatusCreated, &got)
	if got.Status != models.RefundStatusPending {
		t.Fatalf("refund = %s, want pending", got.Status)
	}
	w.refund(order, object{"amount_cents": 1000, "idempotency_key": "2"}).problem(http.StatusConflict, "refund-in-progress")
	w.jobs.run(t, "refund.check")
	wantEvents(t, w, "payment.succeeded", "refund.succeeded")
	if n := len(w.mp.Requests("POST", "/v1/payments/"+order.TransactionID()+"/refunds")); n != 2 {
		t.Errorf("asked %d times, want 2", n)
	}
	w.runJob(intents.CheckRefundArgs{RefundID: got.ID}) // a late repeat does nothing
	if got := w.intent(order.ID.String()).RefundedCents; got != 1000 {
		t.Errorf("refunded = %d, want 1000", got)
	}
}

// The seller has no money left: the refund fails, says so, and the app is
// told. It can be tried again later.
func TestRefunds_Refused(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	order := w.newOrder(s)
	w.receive()
	w.mp.Fail(mercadopago.OpRefund, script.Failure{Status: http.StatusPreconditionRequired, Message: "insufficient_money_for_refund"})
	w.refund(order, object{"idempotency_key": "1"}).problem(http.StatusBadRequest, "provider-rejected")
	w.jobs.run(t)
	wantEvents(t, w, "payment.succeeded", "refund.failed")
	if payload := w.app.last()["payload"].(object); payload["failure"] != "the seller doesn't have enough money on MercadoPago for this refund" {
		t.Errorf("payload = %v, want the reason", payload)
	}
	w.refund(order, object{"idempotency_key": "2"}).is(http.StatusCreated)
}

// A refund made on MercadoPago's own site is recorded too.
func TestRefunds_MadeAtTheProvider(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	order := w.newOrder(s)
	token := w.sellerToken(s.seller)
	direct := &world{t: t, handler: w.mp}
	direct.send("POST", "/v1/payments/"+order.TransactionID()+"/refunds", object{"amount": 10}, http.Header{"Authorization": {"Bearer " + token}}).is(http.StatusCreated)
	w.receive()
	var list struct{ Items []models.Refund }
	w.call("GET", "/intents/"+order.ID.String()+"/refunds", nil).into(http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].RequestedByKind != "provider" || list.Items[0].AmountCents != 1000 {
		t.Errorf("refunds = %+v, want one of 1000 made at the provider", list.Items)
	}
}

func TestRefunds_OfUnpaidAndByOrder(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	open := w.checkout(s, newPix(s.seller, "pix"))
	w.refund(open, object{"idempotency_key": "1"}).problem(http.StatusBadRequest, "intent-status")
	order := w.newOrder(s)
	w.call("POST", "/wallets/"+s.wallet+"/orders/order-1/refunds", object{"amount_cents": 100, "idempotency_key": "1"}).is(http.StatusCreated)
	if got := w.intent(order.ID.String()).RefundedCents; got != 100 {
		t.Errorf("refunded = %d, want 100", got)
	}
}
