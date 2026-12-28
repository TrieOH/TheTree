package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/providers/fakes/script"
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

// A dispute has a webhook of its own. Payssage learns from it alone, also when
// it only names the dispute.
func TestDisputes_OnlyTheirOwnWebhook(t *testing.T) {
	for name, short := range map[string]bool{"names the payment": false, "names only the dispute": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.mp.ShortDisputes = short
			s := w.newShop()
			intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
			w.receive()
			w.outcome(intent, mercadopago.Disputed)
			w.hooks = slices.DeleteFunc(w.hooks, func(h script.Webhook) bool { return !strings.Contains(string(h.Body), "topic_chargebacks_wh") })
			if len(w.hooks) != 1 {
				t.Fatalf("%d webhooks about disputes, want 1", len(w.hooks))
			}
			forged := w.hooks[0]
			forged.Header = forged.Header.Clone()
			forged.Header.Set("X-Signature", "ts=1,v1=00")
			w.send("POST", forged.URL, forged.Body, forged.Header).problem(http.StatusUnauthorized, "webhook-signature-mismatch")

			w.receive()
			wantEvents(t, w, "payment.succeeded", "dispute.opened")
			if got := w.disputes(intent); len(got) != 1 || got[0].Status != models.DisputeStatusOpened {
				t.Errorf("disputes = %+v, want one, opened", got)
			}
		})
	}
}
