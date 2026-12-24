package app

import (
	"net/http"
	"testing"

	"payssage/internal/fakes/mercadopago"
	"payssage/models"
)

func (w *world) disputes(intent models.Intent) []models.Dispute {
	w.t.Helper()
	var list struct{ Items []models.Dispute }
	w.call("GET", "/intents/"+intent.ID.String()+"/disputes", nil).into(http.StatusOK, &list)
	return list.Items
}

func TestDisputes_WonAndLost(t *testing.T) {
	for name, c := range map[string]struct {
		end    mercadopago.Outcome
		status models.DisputeStatus
		paid   models.IntentStatus
		events []string
	}{
		"won":  {mercadopago.Won, models.DisputeStatusWon, models.IntentStatusSucceeded, []string{"payment.succeeded", "dispute.opened", "dispute.won"}},
		"lost": {mercadopago.Lost, models.DisputeStatusLost, models.IntentStatusChargedBack, []string{"payment.succeeded", "dispute.opened", "dispute.lost", "payment.charged_back"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			s := w.newShop()
			intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
			w.receive()

			w.outcome(intent, mercadopago.Disputed)
			w.receive()
			if got := w.intent(intent.ID.String()).Status; got != models.IntentStatusSucceeded {
				t.Errorf("a disputed payment is %s, want succeeded until it's lost", got)
			}
			w.outcome(intent, c.end)
			w.receive()
			w.outcome(intent, c.end) // told twice
			w.receive()
			wantEvents(t, w, c.events...)
			if got := w.intent(intent.ID.String()).Status; got != c.paid {
				t.Errorf("payment = %s, want %s", got, c.paid)
			}
			if got := w.disputes(intent); len(got) != 1 || got[0].Status != c.status || got[0].AmountCents != 5000 {
				t.Errorf("disputes = %+v, want one, %s, of 5000", got, c.status)
			}
		})
	}
}

// Univents keeps the ticket while the dispute is open, and only knows how to
// cancel it from payment.refunded.
func TestDisputes_WhatUniventsHears(t *testing.T) {
	w := newWorld(t)
	_, err := w.pool.Exec(t.Context(), `INSERT INTO wallets (id, owner_id, name, fee_bps) VALUES ($1, $2, 'univents', 500)`, w.univents, w.owner)
	if err != nil {
		t.Fatal(err)
	}
	s := shop{wallet: w.univents.String()}
	w.listen(s.wallet)
	s.seller = w.connect(s.wallet, 9000000077)
	intent := w.checkout(s, univentsCard(s.seller, "order-1", "card-1"))
	w.receive()
	w.outcome(intent, mercadopago.Disputed)
	w.receive()
	wantEvents(t, w, "payment.succeeded", "dispute.opened")
	w.outcome(intent, mercadopago.Lost)
	w.receive()
	wantEvents(t, w, "payment.succeeded", "dispute.opened", "dispute.lost", "payment.refunded", "payment.charged_back")
}
