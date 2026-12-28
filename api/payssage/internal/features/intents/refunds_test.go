package intents_test

import (
	"net/http"
	"slices"
	"sync"
	"testing"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/providers/fakes/script"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestItems(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	order := w.NewOrder(s)
	if len(order.Items) != 2 || order.Items[0].Name != "Ticket" || *order.Items[0].ItemID != "ticket" {
		t.Fatalf("items = %+v, want the two that were sent", order.Items)
	}
	body := api.NewCard(s.Seller, "order-2", "card-2")
	body["items"] = []api.Object{{"name": "Ticket", "quantity": 1, "unit_price_cents": 4999}}
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", body).Problem(http.StatusBadRequest, "validation")
}

func TestRefunds_ByItemByValueAndTheRest(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	order := w.NewOrder(s)
	ticket := order.Items[0].ID

	var got models.Refund
	w.Refund(order, api.Object{"items": []api.Object{{"item_id": ticket, "quantity": 1}}, "reason": "one friend can't come", "idempotency_key": "1"}).Into(http.StatusCreated, &got)
	if got.Status != models.RefundStatusSucceeded || got.AmountCents != 2000 || got.FeeCents != 100 || got.Reason == "" {
		t.Errorf("refund = %+v, want R$ 20 with R$ 1 of our cut", got)
	}
	if got.RequestedByKind != "actor" || got.RequestedByID != w.Owner.String() {
		t.Errorf("asked for by %s %s, want the owner", got.RequestedByKind, got.RequestedByID)
	}
	w.Refund(order, api.Object{"items": []api.Object{{"item_id": ticket, "quantity": 2}}, "idempotency_key": "2"}).Problem(http.StatusConflict, "refund-item")
	w.Refund(order, api.Object{"amount_cents": 3001, "idempotency_key": "3"}).Problem(http.StatusConflict, "refund-too-much")
	w.Refund(order, api.Object{"amount_cents": 500, "idempotency_key": "4"}).Is(http.StatusCreated)

	paid := w.Intent(order.ID.String())
	if paid.Status != models.IntentStatusSucceeded || paid.RefundedCents != 2500 || paid.FeeRefundedCents != 125 || paid.Items[0].RefundedQuantity != 1 {
		t.Errorf("payment = %s, %d refunded, %d of the cut; want succeeded, 2500 and 125", paid.Status, paid.RefundedCents, paid.FeeRefundedCents)
	}

	w.Refund(order, api.Object{"idempotency_key": "5"}).Into(http.StatusCreated, &got)
	if got.AmountCents != 2500 {
		t.Errorf("the rest = %d, want 2500", got.AmountCents)
	}
	w.Receive()
	if paid = w.Intent(order.ID.String()); paid.Status != models.IntentStatusRefunded || paid.RefundedCents != 5000 || paid.FeeRefundedCents != 250 {
		t.Errorf("payment = %s, %d refunded, %d of the cut; want refunded, 5000 and 250", paid.Status, paid.RefundedCents, paid.FeeRefundedCents)
	}
	events := w.App.Events()
	slices.Sort(events)
	if want := []string{"payment.refunded", "payment.succeeded", "refund.succeeded", "refund.succeeded", "refund.succeeded"}; !slices.Equal(events, want) {
		t.Errorf("events = %v, want %v", events, want)
	}
}

// Asking twice pays once, with the same key or at the same time.
func TestRefunds_OnlyOnce(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	order := w.NewOrder(s)
	var first, second models.Refund
	w.Refund(order, api.Object{"amount_cents": 1000, "idempotency_key": "1"}).Into(http.StatusCreated, &first)
	w.Refund(order, api.Object{"amount_cents": 1000, "idempotency_key": "1"}).Into(http.StatusCreated, &second)
	if first.ID != second.ID {
		t.Error("the same key made two refunds")
	}
	w.Refund(order, api.Object{"amount_cents": 1001, "idempotency_key": "1"}).Problem(http.StatusConflict, "refund-key-reused")

	var wg sync.WaitGroup
	for _, key := range []string{"a", "b", "c", "d"} {
		wg.Go(func() { w.Refund(order, api.Object{"amount_cents": 3000, "idempotency_key": key}) })
	}
	wg.Wait()
	if got := w.Intent(order.ID.String()).RefundedCents; got != 4000 {
		t.Errorf("refunded = %d, want 4000: only one of the four fits", got)
	}
}

// Nobody knows if it happened: the refund stays pending, blocks others, and
// is asked for again under the same key.
func TestRefunds_UnknownOutcome(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	order := w.NewOrder(s)
	w.Receive()
	w.MP.Fail(mercadopago.OpRefund, script.Failure{Status: http.StatusTooManyRequests})
	var got models.Refund
	w.Refund(order, api.Object{"amount_cents": 1000, "idempotency_key": "1"}).Into(http.StatusCreated, &got)
	if got.Status != models.RefundStatusPending {
		t.Fatalf("refund = %s, want pending", got.Status)
	}
	w.Refund(order, api.Object{"amount_cents": 1000, "idempotency_key": "2"}).Problem(http.StatusConflict, "refund-in-progress")
	w.Jobs.Work(t, "refund.check")
	api.WantEvents(t, w, "payment.succeeded", "refund.succeeded")
	if n := len(w.MP.Requests("POST", "/v1/payments/"+order.TransactionID()+"/refunds")); n != 2 {
		t.Errorf("asked %d times, want 2", n)
	}
	w.RunJob("refund.check", models.RefundCheck{RefundID: got.ID}) // a late repeat does nothing
	if got := w.Intent(order.ID.String()).RefundedCents; got != 1000 {
		t.Errorf("refunded = %d, want 1000", got)
	}
}

// The seller has no money left: the refund fails, says so, and the app is
// told. It can be tried again later.
func TestRefunds_Refused(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	order := w.NewOrder(s)
	w.Receive()
	w.MP.Fail(mercadopago.OpRefund, script.Failure{Status: http.StatusPreconditionRequired, Message: "insufficient_money_for_refund"})
	w.Refund(order, api.Object{"idempotency_key": "1"}).Problem(http.StatusBadRequest, "provider-rejected")
	w.Jobs.Work(t)
	api.WantEvents(t, w, "payment.succeeded", "refund.failed")
	if payload := w.App.Last()["payload"].(api.Object); payload["failure"] != "the seller doesn't have enough money on MercadoPago for this refund" {
		t.Errorf("payload = %v, want the reason", payload)
	}
	w.Refund(order, api.Object{"idempotency_key": "2"}).Is(http.StatusCreated)
}

// A refund made on MercadoPago's own site is recorded too.
func TestRefunds_MadeAtTheProvider(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	order := w.NewOrder(s)
	token := w.SellerToken(s.Seller)
	direct := &api.API{T: t, Handler: w.MP}
	direct.Send("POST", "/v1/payments/"+order.TransactionID()+"/refunds", api.Object{"amount": 10}, http.Header{"Authorization": {"Bearer " + token}}).Is(http.StatusCreated)
	w.Receive()
	var list struct{ Items []models.Refund }
	w.Call("GET", "/intents/"+order.ID.String()+"/refunds", nil).Into(http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].RequestedByKind != "provider" || list.Items[0].AmountCents != 1000 {
		t.Errorf("refunds = %+v, want one of 1000 made at the provider", list.Items)
	}
}

func TestRefunds_OfUnpaidAndByOrder(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	open := w.Checkout(s, api.NewPix(s.Seller, "pix"))
	w.Refund(open, api.Object{"idempotency_key": "1"}).Problem(http.StatusBadRequest, "intent-status")
	order := w.NewOrder(s)
	w.Call("POST", "/wallets/"+s.Wallet+"/orders/order-1/refunds", api.Object{"amount_cents": 100, "idempotency_key": "1"}).Is(http.StatusCreated)
	if got := w.Intent(order.ID.String()).RefundedCents; got != 100 {
		t.Errorf("refunded = %d, want 100", got)
	}
}
