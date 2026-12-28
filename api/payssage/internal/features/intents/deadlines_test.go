package intents_test

import (
	"net/http"
	"testing"
	"time"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/providers/fakes/script"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestDeadline_CancelsAnyMethodAtTheProvider(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	in := time.Now().Add(10 * time.Minute).UTC().Truncate(time.Millisecond)

	pix := api.NewPix(s.Seller, "pix")
	pix["expires_at"] = in
	card := api.NewCard(s.Seller, "card", "card-1")
	card["expires_at"] = in
	w.MP.Next(mercadopago.Pending, mercadopago.InReview)
	for _, body := range []api.Object{pix, card} {
		intent := w.Checkout(s, body)
		if !intent.ExpiresAt.Equal(in) {
			t.Fatalf("expires_at = %v, want %v", intent.ExpiresAt, in)
		}
		w.PassDeadline(intent)
		if got := w.Intent(intent.ID.String()).Status; got != models.IntentStatusCancelled {
			t.Errorf("status = %s, want cancelled", got)
		}
	}
	sent, err := time.Parse(time.RFC3339, w.MP.Requests("POST", "/v1/payments")[0].Body["date_of_expiration"].(string))
	if err != nil || !sent.Equal(in) {
		t.Errorf("sent deadline %v (%v), want %v", sent, err, in)
	}
	// The provider's own webhooks arrive after, and repeat nothing.
	api.WantEvents(t, w, "payment.cancelled", "payment.cancelled")
	w.Receive()
	api.WantEvents(t, w, "payment.cancelled", "payment.cancelled")
}

// The provider is down at the deadline: the check fails, and the job is tried
// again until it works.
func TestDeadline_ProviderDown(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	w.MP.Fail(mercadopago.OpCancel, script.Failure{Status: http.StatusInternalServerError})
	w.PassDeadline(intent)
	if got := w.Intent(intent.ID.String()).Status; got != models.IntentStatusPending {
		t.Fatalf("status = %s, want still pending", got)
	}
	w.RunJob("payment.check", models.PaymentCheck{IntentID: intent.ID})
	if got := w.Intent(intent.ID.String()).Status; got != models.IntentStatusCancelled {
		t.Errorf("status = %s, want cancelled", got)
	}
}

// A payment that gets through after its deadline is reported as paid and
// late, and never refunded by itself.
func TestDeadline_PaidLate(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	w.PassDeadline(intent)
	w.Outcome(intent, mercadopago.Approved)
	w.Receive()

	api.WantEvents(t, w, "payment.cancelled", "payment.succeeded")
	if w.App.Last()["late"] != true {
		t.Errorf("event = %v, want late", w.App.Last())
	}
	got := w.Intent(intent.ID.String())
	if got.Status != models.IntentStatusSucceeded || !got.Late {
		t.Errorf("intent = %s, late %t; want succeeded and late", got.Status, got.Late)
	}
}

// Paid just before the deadline, with the webhook lost: the check finds the
// payment instead of cancelling it.
func TestDeadline_PaidInTimeButNotHeardOf(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	w.MP.Now = func() time.Time { return time.Now().Add(-time.Hour) }
	w.Outcome(intent, mercadopago.Approved)
	w.PassDeadline(intent)
	api.WantEvents(t, w, "payment.succeeded")
	if w.Intent(intent.ID.String()).Late {
		t.Error("it was paid in time")
	}
}

// The checkout's answer never came. At the deadline Payssage finds what was
// charged, or that nothing was.
func TestDeadline_LostAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		charged bool
		want    models.IntentStatus
	}{
		"nothing was made": {false, models.IntentStatusCancelled},
		"it was charged":   {true, models.IntentStatusSucceeded},
	} {
		t.Run(name, func(t *testing.T) {
			w := api.New(t)
			s := w.NewShop()
			for range 12 { // Payssage tries 3 times, and Go resends each dropped one
				w.MP.Fail(mercadopago.OpCreate, script.Failure{Drop: true, AfterDoing: c.charged})
			}
			w.MP.Fail(mercadopago.OpSearch, script.Failure{Status: http.StatusInternalServerError})
			body := api.NewCard(s.Seller, "order-1", "card-1")
			body["expires_at"] = time.Now().Add(time.Minute)
			w.Call("POST", "/wallets/"+s.Wallet+"/intents", body).Problem(http.StatusBadGateway, "provider-request-failed")
			w.PassDeadline(order(w, s, "order-1"))
			if got := order(w, s, "order-1").Status; got != c.want {
				t.Errorf("status = %s, want %s", got, c.want)
			}
		})
	}
}

func TestDeadline_Defaults(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	minutes := func(intent models.Intent) int {
		if intent.ExpiresAt == nil {
			return 0
		}
		return int(time.Until(*intent.ExpiresAt).Round(time.Minute).Minutes())
	}
	if got := minutes(w.Checkout(s, api.NewPix(s.Seller, "1"))); got != 30 {
		t.Errorf("a Pix without a deadline has %d minutes, want 30", got)
	}
	w.MP.Next(mercadopago.InReview)
	if got := minutes(w.Checkout(s, api.NewCard(s.Seller, "2", "c1"))); got != 0 {
		t.Errorf("a card without a deadline has %d minutes, want none", got)
	}

	var wallet models.Wallet
	w.Call("PATCH", "/wallets/"+s.Wallet+"/settings", api.Object{"default_deadline_minutes": 10}).Into(http.StatusOK, &wallet)
	if wallet.DefaultDeadlineMinutes == nil || *wallet.DefaultDeadlineMinutes != 10 {
		t.Fatalf("wallet = %+v, want a default of 10", wallet)
	}
	w.MP.Next(mercadopago.Pending, mercadopago.InReview)
	for i, body := range []api.Object{api.NewPix(s.Seller, "3"), api.NewCard(s.Seller, "4", "c2")} {
		if got := minutes(w.Checkout(s, body)); got != 10 {
			t.Errorf("payment %d has %d minutes, want the wallet's 10", i, got)
		}
	}
	w.Call("PATCH", "/wallets/"+s.Wallet+"/settings", api.Object{"default_deadline_minutes": 0}).Into(http.StatusOK, &wallet)
	if wallet.DefaultDeadlineMinutes != nil {
		t.Error("0 didn't turn the default off")
	}

	past := api.NewPix(s.Seller, "5")
	past["expires_at"] = time.Now().Add(-time.Minute)
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", past).Problem(http.StatusBadRequest, "deadline-in-the-past")
}
