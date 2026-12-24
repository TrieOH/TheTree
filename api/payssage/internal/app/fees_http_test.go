package app

import (
	"encoding/json"
	"net/http"
	"testing"

	"payssage/internal/fakes/mercadopago"
	"payssage/internal/sqlc"
	"payssage/models"
)

// Changing the wallet's fee never changes the numbers of older payments.
func TestFees_EachPaymentKeepsItsOwn(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	w.call("PATCH", "/wallets/"+s.wallet+"/fee", object{"fee_bps": 1000}).is(http.StatusNoContent)

	got := w.intent(intent.ID.String())
	if *got.FeeBps != 500 || got.FeeCents != 250 || *got.FeeReceivedCents != 250 {
		t.Errorf("fee = %d bps, %d asked, %d received; want 500, 250, 250", *got.FeeBps, got.FeeCents, *got.FeeReceivedCents)
	}

	w.call("POST", "/intents/"+intent.ID.String()+"/refunds", object{"idempotency_key": "all"}).is(http.StatusCreated)
	w.receive()
	got = w.intent(intent.ID.String())
	if *got.FeeReceivedCents != 250 || got.FeeRefundedCents != 250 {
		t.Errorf("after the refund: %d received, %d returned; want 250, 250", *got.FeeReceivedCents, got.FeeRefundedCents)
	}
}

// A card in review isn't an unpaid Pix: the buyer must wait, not pay again.
func TestInReview(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.mp.Next(mercadopago.InReview)
	intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	if intent.Status != models.IntentStatusInReview {
		t.Fatalf("status = %s, want in_review", intent.Status)
	}
	if intent.FeeReceivedCents != nil {
		t.Error("a payment in review has paid no fee yet")
	}
	again := w.checkout(s, newCard(s.seller, "order-1", "card-2"))
	if again.ID != intent.ID || len(w.mp.Requests("POST", "/v1/payments")) != 1 {
		t.Error("the same order was charged again while in review")
	}
	w.receive()
	w.outcome(intent, mercadopago.HighRisk)
	w.receive()
	wantEvents(t, w, "payment.in_review", "payment.rejected")
}

// An answer read before a webhook but saved after it must not undo it.
func TestStaleAnswerDoesNotUndoAFinishedPayment(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	for _, c := range []struct{ stored, answer, want models.IntentStatus }{
		{models.IntentStatusRejected, models.IntentStatusInReview, models.IntentStatusRejected},
		{models.IntentStatusRefunded, models.IntentStatusSucceeded, models.IntentStatusRefunded},
		{models.IntentStatusCancelled, models.IntentStatusSucceeded, models.IntentStatusSucceeded}, // paid late
		{models.IntentStatusInReview, models.IntentStatusRejected, models.IntentStatusRejected},
	} {
		_, err := w.pool.Exec(t.Context(), `UPDATE intents SET status = $2 WHERE id = $1`, intent.ID, c.stored)
		if err != nil {
			t.Fatal(err)
		}
		got, err := sqlc.NewDB(w.pool).UpdateIntent(t.Context(), sqlc.UpdateIntentParams{
			ID: intent.ID, Status: c.answer, ProviderData: json.RawMessage(`{}`), Checkout: &models.Checkout{},
		})
		if err != nil || got.Status != c.want {
			t.Errorf("%s then %s = %v (%v), want %s", c.stored, c.answer, got, err, c.want)
		}
	}
}
