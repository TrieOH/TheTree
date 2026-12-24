package app

import (
	"net/http"
	"testing"
	"time"

	"payssage/internal/fakes/mercadopago"
	"payssage/internal/fakes/script"
	"payssage/internal/features/intents"
	"payssage/models"
)

// passDeadline moves a payment's deadline into the past and runs its check.
func (w *world) passDeadline(intent models.Intent) {
	w.t.Helper()
	_, err := w.pool.Exec(w.t.Context(), `UPDATE intents SET expires_at = now() - interval '1 minute' WHERE id = $1`, intent.ID)
	if err != nil {
		w.t.Fatal(err)
	}
	w.jobs.run(w.t, "payment.check")
}

func TestDeadline_CancelsAnyMethodAtTheProvider(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	in := time.Now().Add(10 * time.Minute).UTC().Truncate(time.Millisecond)

	pix := univentsPix(s.seller, "pix")
	pix["expires_at"] = in
	card := univentsCard(s.seller, "card", "card-1")
	card["expires_at"] = in
	w.mp.Next(mercadopago.Pending, mercadopago.InReview)
	for _, body := range []object{pix, card} {
		intent := w.checkout(s, body)
		if !intent.ExpiresAt.Equal(in) {
			t.Fatalf("expires_at = %v, want %v", intent.ExpiresAt, in)
		}
		w.passDeadline(intent)
		if got := w.intent(intent.ID.String()).Status; got != models.IntentStatusCancelled {
			t.Errorf("status = %s, want cancelled", got)
		}
	}
	sent, err := time.Parse(time.RFC3339, w.mp.Requests("POST", "/v1/payments")[0].Body["date_of_expiration"].(string))
	if err != nil || !sent.Equal(in) {
		t.Errorf("sent deadline %v (%v), want %v", sent, err, in)
	}
	// The provider's own webhooks arrive after, and repeat nothing.
	wantEvents(t, w, "payment.cancelled", "payment.cancelled")
	w.receive()
	wantEvents(t, w, "payment.cancelled", "payment.cancelled")
}

// The provider is down at the deadline: the check fails, and the job is tried
// again until it works.
func TestDeadline_ProviderDown(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, univentsPix(s.seller, "order-1"))
	w.mp.Fail(mercadopago.OpCancel, script.Failure{Status: http.StatusInternalServerError})
	w.passDeadline(intent)
	if got := w.intent(intent.ID.String()).Status; got != models.IntentStatusPending {
		t.Fatalf("status = %s, want still pending", got)
	}
	w.runJob(intents.CheckArgs{IntentID: intent.ID})
	if got := w.intent(intent.ID.String()).Status; got != models.IntentStatusCancelled {
		t.Errorf("status = %s, want cancelled", got)
	}
}

// A payment that gets through after its deadline is reported as paid and
// late, and never refunded by itself.
func TestDeadline_PaidLate(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, univentsPix(s.seller, "order-1"))
	w.passDeadline(intent)
	w.outcome(intent, mercadopago.Approved)
	w.receive()

	wantEvents(t, w, "payment.cancelled", "payment.succeeded")
	if w.app.last()["late"] != true {
		t.Errorf("event = %v, want late", w.app.last())
	}
	got := w.intent(intent.ID.String())
	if got.Status != models.IntentStatusSucceeded || !got.Late {
		t.Errorf("intent = %s, late %t; want succeeded and late", got.Status, got.Late)
	}
}

// Paid just before the deadline, with the webhook lost: the check finds the
// payment instead of cancelling it.
func TestDeadline_PaidInTimeButNotHeardOf(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, univentsPix(s.seller, "order-1"))
	w.mp.Now = func() time.Time { return time.Now().Add(-time.Hour) }
	w.outcome(intent, mercadopago.Approved)
	w.passDeadline(intent)
	wantEvents(t, w, "payment.succeeded")
	if w.intent(intent.ID.String()).Late {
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
			w := newWorld(t)
			s := w.newShop()
			for range 12 { // Payssage tries 3 times, and Go resends each dropped one
				w.mp.Fail(mercadopago.OpCreate, script.Failure{Drop: true, AfterDoing: c.charged})
			}
			w.mp.Fail(mercadopago.OpSearch, script.Failure{Status: http.StatusInternalServerError})
			body := univentsCard(s.seller, "order-1", "card-1")
			body["expires_at"] = time.Now().Add(time.Minute)
			w.call("POST", "/wallets/"+s.wallet+"/intents", body).problem(http.StatusBadGateway, "provider-request-failed")
			w.passDeadline(w.order(s, "order-1"))
			if got := w.order(s, "order-1").Status; got != c.want {
				t.Errorf("status = %s, want %s", got, c.want)
			}
		})
	}
}

func TestDeadline_Defaults(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	minutes := func(intent models.Intent) int {
		if intent.ExpiresAt == nil {
			return 0
		}
		return int(time.Until(*intent.ExpiresAt).Round(time.Minute).Minutes())
	}
	if got := minutes(w.checkout(s, univentsPix(s.seller, "1"))); got != 30 {
		t.Errorf("a Pix without a deadline has %d minutes, want 30", got)
	}
	w.mp.Next(mercadopago.InReview)
	if got := minutes(w.checkout(s, univentsCard(s.seller, "2", "c1"))); got != 0 {
		t.Errorf("a card without a deadline has %d minutes, want none", got)
	}

	var wallet models.Wallet
	w.call("PATCH", "/wallets/"+s.wallet+"/settings", object{"default_deadline_minutes": 10}).into(http.StatusOK, &wallet)
	if wallet.DefaultDeadlineMinutes == nil || *wallet.DefaultDeadlineMinutes != 10 {
		t.Fatalf("wallet = %+v, want a default of 10", wallet)
	}
	w.mp.Next(mercadopago.Pending, mercadopago.InReview)
	for i, body := range []object{univentsPix(s.seller, "3"), univentsCard(s.seller, "4", "c2")} {
		if got := minutes(w.checkout(s, body)); got != 10 {
			t.Errorf("payment %d has %d minutes, want the wallet's 10", i, got)
		}
	}
	w.call("PATCH", "/wallets/"+s.wallet+"/settings", object{"default_deadline_minutes": 0}).into(http.StatusOK, &wallet)
	if wallet.DefaultDeadlineMinutes != nil {
		t.Error("0 didn't turn the default off")
	}

	past := univentsPix(s.seller, "5")
	past["expires_at"] = time.Now().Add(-time.Minute)
	w.call("POST", "/wallets/"+s.wallet+"/intents", past).problem(http.StatusBadRequest, "deadline-in-the-past")
}
