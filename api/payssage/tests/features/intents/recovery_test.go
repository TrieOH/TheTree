package intents_test

import (
	"net/http"
	"testing"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/providers/fakes/script"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

// lose throws away the webhooks the fake has sent: they never arrive.
func lose(w *api.API) {
	w.Mu.Lock()
	defer w.Mu.Unlock()
	w.Hooks = nil
}

func TestRecovery_MissedWebhooks(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()

	// A card approved at once: the app is told even if no webhook comes.
	w.Checkout(s, api.NewCard(s.Seller, "card", "card-1"))
	lose(w)
	w.Jobs.Work(t, "payment.check")
	api.WantEvents(t, w, "payment.succeeded")

	// A card in review, decided later without a word.
	w.MP.Next(mercadopago.InReview)
	intent := w.Checkout(s, api.NewCard(s.Seller, "review", "card-2"))
	w.Outcome(intent, mercadopago.Approved)
	lose(w)
	w.Jobs.Work(t, "payment.check")
	api.WantEvents(t, w, "payment.succeeded", "payment.succeeded")
	if got := w.Intent(intent.ID.String()).Status; got != models.IntentStatusSucceeded {
		t.Errorf("status = %s, want succeeded", got)
	}

	// Nothing is left to check, and a webhook that comes at last is a repeat.
	w.Jobs.Work(t, "payment.check")
	if n := len(w.Jobs.Take()); n != 0 {
		t.Errorf("%d jobs left", n)
	}
	w.Outcome(intent, mercadopago.Approved)
	w.Receive()
	api.WantEvents(t, w, "payment.succeeded", "payment.succeeded")
}

// The check's job was lost with its queue. The sweep finds it.
func TestRecovery_LostCheck(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	w.Outcome(intent, mercadopago.Approved)
	lose(w)
	w.Jobs.Take()
	w.RunJob("payment.sweep", nil)
	api.WantEvents(t, w) // not overdue yet

	_, err := w.DB.Pool.Exec(t.Context(), `UPDATE intents SET check_at = now() - interval '1 hour'`)
	if err != nil {
		t.Fatal(err)
	}
	w.RunJob("payment.sweep", nil)
	api.WantEvents(t, w, "payment.succeeded")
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
			w := api.New(t)
			s := w.NewShop()
			intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
			for range 12 {
				w.MP.Fail(mercadopago.OpRefund, f)
			}
			w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
			got := w.Intent(intent.ID.String())
			if got.Status != models.IntentStatusRefunded || api.ProviderData(t, got).RefundID == nil {
				t.Errorf("intent = %s, want refunded, with the refund's ID", got.Status)
			}
		})
	}
	t.Run("a refund that really failed", func(t *testing.T) {
		w := api.New(t)
		s := w.NewShop()
		intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
		w.MP.Fail(mercadopago.OpRefund, script.Failure{Status: http.StatusTooManyRequests})
		w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
		if got := w.Intent(intent.ID.String()); got.Status != models.IntentStatusSucceeded || got.RefundedCents != 0 {
			t.Errorf("payment = %s with %d refunded, want it still paid", got.Status, got.RefundedCents)
		}
	})
}

// The buyer pays while the app cancels: the app learns it was paid.
func TestRecovery_CancelOfSomethingPaid(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	w.Outcome(intent, mercadopago.Approved)
	lose(w)
	w.Call("POST", "/intents/"+intent.ID.String()+"/cancel", nil).Problem(http.StatusBadRequest, "provider-rejected")
	if got := w.Intent(intent.ID.String()).Status; got != models.IntentStatusSucceeded {
		t.Errorf("status = %s, want succeeded", got)
	}
}

// The app only knows its order ID, because the checkout's answer was lost.
func TestRecovery_CancelByOrderAfterALostAnswer(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	for range 12 {
		w.MP.Fail(mercadopago.OpCreate, script.Failure{Drop: true, AfterDoing: true})
	}
	w.MP.Fail(mercadopago.OpSearch, script.Failure{Status: http.StatusInternalServerError})
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", api.NewPix(s.Seller, "order-1")).Is(http.StatusBadGateway)
	w.Call("POST", "/wallets/"+s.Wallet+"/orders/order-1/cancel", nil).Is(http.StatusOK)
	if got := order(w, s, "order-1").Status; got != models.IntentStatusCancelled {
		t.Errorf("status = %s, want cancelled", got)
	}
}

// Nothing was charged and the app was told right away, so no event follows.
func TestRecovery_RefusedCheckoutSendsNoEvent(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	body := api.NewPix(s.Seller, "order-1")
	body["buyer"] = api.Object{"email": "b@example.com", "document": "11111111112"}
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", body).Is(http.StatusBadRequest)
	w.Jobs.Work(t, "payment.check")
	api.WantEvents(t, w)
}

// Every answer to the charge is lost. Payssage looks for it instead of
// failing.
func TestRecovery_ChargeFoundAfterNoAnswer(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	for range 12 {
		w.MP.Fail(mercadopago.OpCreate, script.Failure{Drop: true, AfterDoing: true})
	}
	if got := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1")).Status; got != models.IntentStatusSucceeded {
		t.Errorf("status = %s, want succeeded", got)
	}
}

// The seller left without a word, and their token died. Payssage keeps asking,
// because they may come back, and tells us.
func TestRecovery_TokenDied(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	w.Outcome(intent, mercadopago.Approved)
	w.MP.Disconnect(9000000002, "client-"+s.Wallet)
	lose(w)
	w.Jobs.Work(t, "payment.check")
	if got := w.Intent(intent.ID.String()); got.Status != models.IntentStatusPending || got.Unfollowed {
		t.Fatalf("payment = %s, unfollowed %t; want it still pending and followed", got.Status, got.Unfollowed)
	}
	w.ConnectAs(s, s.Seller, 9000000002)
	w.Jobs.Work(t, "payment.check")
	if got := w.Intent(intent.ID.String()).Status; got != models.IntentStatusSucceeded {
		t.Errorf("payment = %s once the seller is back, want succeeded", got)
	}
}
