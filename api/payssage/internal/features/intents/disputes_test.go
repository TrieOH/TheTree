package intents_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/providers/fakes/script"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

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
			w := api.New(t)
			s := w.NewShop()
			intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
			w.Receive()

			w.Outcome(intent, mercadopago.Disputed)
			w.Receive()
			if got := w.Intent(intent.ID.String()).Status; got != models.IntentStatusSucceeded {
				t.Errorf("a disputed payment is %s, want succeeded until it's lost", got)
			}
			w.Outcome(intent, c.end)
			w.Receive()
			w.Outcome(intent, c.end) // told twice
			w.Receive()
			api.WantEvents(t, w, c.events...)
			if got := w.Intent(intent.ID.String()).Status; got != c.paid {
				t.Errorf("payment = %s, want %s", got, c.paid)
			}
			if got := w.Disputes(intent); len(got) != 1 || got[0].Status != c.status || got[0].AmountCents != 5000 {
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
			w := api.New(t)
			w.MP.ShortDisputes = short
			s := w.NewShop()
			intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
			w.Receive()
			w.Outcome(intent, mercadopago.Disputed)
			w.Hooks = slices.DeleteFunc(w.Hooks, func(h script.Webhook) bool { return !strings.Contains(string(h.Body), "topic_chargebacks_wh") })
			if len(w.Hooks) != 1 {
				t.Fatalf("%d webhooks about disputes, want 1", len(w.Hooks))
			}
			forged := w.Hooks[0]
			forged.Header = forged.Header.Clone()
			forged.Header.Set("X-Signature", "ts=1,v1=00")
			w.Send("POST", forged.URL, forged.Body, forged.Header).Problem(http.StatusUnauthorized, "webhook-signature-mismatch")

			w.Receive()
			api.WantEvents(t, w, "payment.succeeded", "dispute.opened")
			if got := w.Disputes(intent); len(got) != 1 || got[0].Status != models.DisputeStatusOpened {
				t.Errorf("disputes = %+v, want one, opened", got)
			}
		})
	}
}
