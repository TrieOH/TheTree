package intents_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"payssage/gen/db"
	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

// Changing the wallet's fee never changes the numbers of older payments.
func TestFees_EachPaymentKeepsItsOwn(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	w.Call("PATCH", "/wallets/"+s.Wallet+"/fee", api.Object{"fee_bps": 1000}).Is(http.StatusNoContent)

	got := w.Intent(intent.ID.String())
	if *got.FeeBps != 500 || got.FeeCents != 250 || *got.FeeReceivedCents != 250 {
		t.Errorf("fee = %d bps, %d asked, %d received; want 500, 250, 250", *got.FeeBps, got.FeeCents, *got.FeeReceivedCents)
	}

	w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
	w.Receive()
	got = w.Intent(intent.ID.String())
	if *got.FeeReceivedCents != 250 || got.FeeRefundedCents != 250 {
		t.Errorf("after the refund: %d received, %d returned; want 250, 250", *got.FeeReceivedCents, got.FeeRefundedCents)
	}
}

// A card in review isn't an unpaid Pix: the buyer must wait, not pay again.
func TestInReview(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.MP.Next(mercadopago.InReview)
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	if intent.Status != models.IntentStatusInReview {
		t.Fatalf("status = %s, want in_review", intent.Status)
	}
	if intent.FeeReceivedCents != nil {
		t.Error("a payment in review has paid no fee yet")
	}
	again := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-2"))
	if again.ID != intent.ID || len(w.MP.Requests("POST", "/v1/payments")) != 1 {
		t.Error("the same order was charged again while in review")
	}
	w.Receive()
	w.Outcome(intent, mercadopago.HighRisk)
	w.Receive()
	api.WantEvents(t, w, "payment.in_review", "payment.rejected")
}

// An answer read before a webhook but saved after it must not undo it.
func TestStaleAnswerDoesNotUndoAFinishedPayment(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	for _, c := range []struct{ stored, answer, want models.IntentStatus }{
		{models.IntentStatusRejected, models.IntentStatusInReview, models.IntentStatusRejected},
		{models.IntentStatusRefunded, models.IntentStatusSucceeded, models.IntentStatusRefunded},
		{models.IntentStatusCancelled, models.IntentStatusSucceeded, models.IntentStatusSucceeded}, // paid late
		{models.IntentStatusInReview, models.IntentStatusRejected, models.IntentStatusRejected},
	} {
		_, err := w.DB.Pool.Exec(t.Context(), `UPDATE intents SET status = $2 WHERE id = $1`, intent.ID, c.stored)
		if err != nil {
			t.Fatal(err)
		}
		got, err := db.NewDB(w.DB.Pool).UpdateIntent(t.Context(), db.UpdateIntentParams{
			ID: intent.ID, Status: c.answer, ProviderData: json.RawMessage(`{}`), Checkout: &models.Checkout{},
		})
		if err != nil || got.Status != c.want {
			t.Errorf("%s then %s = %v (%v), want %s", c.stored, c.answer, got, err, c.want)
		}
	}
}
