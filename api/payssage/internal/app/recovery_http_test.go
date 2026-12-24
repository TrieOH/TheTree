package app

import (
	"net/http"
	"testing"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	"payssage/internal/fakes/mercadopago"
	"payssage/internal/fakes/script"
	"payssage/internal/features/intents"
	"payssage/models"
)

// lose throws away the webhooks the fake has sent: they never arrive.
func (w *world) lose() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.hooks = nil
}

func TestRecovery_MissedWebhooks(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()

	// A card approved at once: the app is told even if no webhook comes.
	w.checkout(s, newCard(s.seller, "card", "card-1"))
	w.lose()
	w.jobs.run(t, "payment.check")
	wantEvents(t, w, "payment.succeeded")

	// A card in review, decided later without a word.
	w.mp.Next(mercadopago.InReview)
	intent := w.checkout(s, newCard(s.seller, "review", "card-2"))
	w.outcome(intent, mercadopago.Approved)
	w.lose()
	w.jobs.run(t, "payment.check")
	wantEvents(t, w, "payment.succeeded", "payment.succeeded")
	if got := w.intent(intent.ID.String()).Status; got != models.IntentStatusSucceeded {
		t.Errorf("status = %s, want succeeded", got)
	}

	// Nothing is left to check, and a webhook that comes at last is a repeat.
	w.jobs.run(t, "payment.check")
	if n := len(w.jobs.queue); n != 0 {
		t.Errorf("%d jobs left", n)
	}
	w.outcome(intent, mercadopago.Approved)
	w.receive()
	wantEvents(t, w, "payment.succeeded", "payment.succeeded")
}

// The check's job was lost with its queue. The sweep finds it.
func TestRecovery_LostCheck(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, newPix(s.seller, "order-1"))
	w.outcome(intent, mercadopago.Approved)
	w.lose()
	w.jobs.queue = nil
	w.runJob(libjobs.New(intents.SweepJob, nil))
	wantEvents(t, w) // not overdue yet

	_, err := w.pool.Exec(t.Context(), `UPDATE intents SET check_at = now() - interval '1 hour'`)
	if err != nil {
		t.Fatal(err)
	}
	w.runJob(libjobs.New(intents.SweepJob, nil))
	wantEvents(t, w, "payment.succeeded")
}

// Two real refunds answered 429 and went through. Payssage reads the payment
// again before it reports a failure.
func TestRecovery_RefundThatFailedButHappened(t *testing.T) {
	for name, f := range map[string]script.Failure{
		"429":       {Status: http.StatusTooManyRequests, AfterDoing: true},
		"500":       {Status: http.StatusInternalServerError, AfterDoing: true},
		"no answer": {Drop: true, AfterDoing: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			s := w.newShop()
			intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
			for range 12 {
				w.mp.Fail(mercadopago.OpRefund, f)
			}
			w.call("POST", "/intents/"+intent.ID.String()+"/refunds", object{"idempotency_key": "all"}).is(http.StatusCreated)
			got := w.intent(intent.ID.String())
			if got.Status != models.IntentStatusRefunded || providerData(t, got).RefundID == nil {
				t.Errorf("intent = %s, want refunded, with the refund's ID", got.Status)
			}
		})
	}
	t.Run("a refund that really failed", func(t *testing.T) {
		w := newWorld(t)
		s := w.newShop()
		intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
		w.mp.Fail(mercadopago.OpRefund, script.Failure{Status: http.StatusTooManyRequests})
		w.call("POST", "/intents/"+intent.ID.String()+"/refunds", object{"idempotency_key": "all"}).is(http.StatusCreated)
		if got := w.intent(intent.ID.String()); got.Status != models.IntentStatusSucceeded || got.RefundedCents != 0 {
			t.Errorf("payment = %s with %d refunded, want it still paid", got.Status, got.RefundedCents)
		}
	})
}

// The buyer pays while the app cancels: the app learns it was paid.
func TestRecovery_CancelOfSomethingPaid(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, newPix(s.seller, "order-1"))
	w.outcome(intent, mercadopago.Approved)
	w.lose()
	w.call("POST", "/intents/"+intent.ID.String()+"/cancel", nil).problem(http.StatusBadRequest, "provider-rejected")
	if got := w.intent(intent.ID.String()).Status; got != models.IntentStatusSucceeded {
		t.Errorf("status = %s, want succeeded", got)
	}
}

// The app only knows its order ID, because the checkout's answer was lost.
func TestRecovery_CancelByOrderAfterALostAnswer(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	for range 12 {
		w.mp.Fail(mercadopago.OpCreate, script.Failure{Drop: true, AfterDoing: true})
	}
	w.mp.Fail(mercadopago.OpSearch, script.Failure{Status: http.StatusInternalServerError})
	w.call("POST", "/wallets/"+s.wallet+"/intents", newPix(s.seller, "order-1")).is(http.StatusBadGateway)
	w.call("POST", "/wallets/"+s.wallet+"/orders/order-1/cancel", nil).is(http.StatusOK)
	if got := w.order(s, "order-1").Status; got != models.IntentStatusCancelled {
		t.Errorf("status = %s, want cancelled", got)
	}
}

// Nothing was charged and the app was told right away, so no event follows.
func TestRecovery_RefusedCheckoutSendsNoEvent(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	body := newPix(s.seller, "order-1")
	body["buyer"] = object{"email": "b@example.com", "document": "11111111112"}
	w.call("POST", "/wallets/"+s.wallet+"/intents", body).is(http.StatusBadRequest)
	w.jobs.run(t, "payment.check")
	wantEvents(t, w)
}

// Every answer to the charge is lost. Payssage looks for it instead of
// failing.
func TestRecovery_ChargeFoundAfterNoAnswer(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	for range 12 {
		w.mp.Fail(mercadopago.OpCreate, script.Failure{Drop: true, AfterDoing: true})
	}
	if got := w.checkout(s, newCard(s.seller, "order-1", "card-1")).Status; got != models.IntentStatusSucceeded {
		t.Errorf("status = %s, want succeeded", got)
	}
}

// The seller left without a word, and their token died. Payssage keeps asking,
// because they may come back, and tells us.
func TestRecovery_TokenDied(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, newPix(s.seller, "order-1"))
	w.outcome(intent, mercadopago.Approved)
	w.mp.Disconnect(9000000002, "client-"+s.wallet)
	w.lose()
	w.jobs.run(t, "payment.check")
	if got := w.intent(intent.ID.String()); got.Status != models.IntentStatusPending || got.Unfollowed {
		t.Fatalf("payment = %s, unfollowed %t; want it still pending and followed", got.Status, got.Unfollowed)
	}
	w.connectAs(s, s.seller, 9000000002)
	w.jobs.run(t, "payment.check")
	if got := w.intent(intent.ID.String()).Status; got != models.IntentStatusSucceeded {
		t.Errorf("payment = %s once the seller is back, want succeeded", got)
	}
}
