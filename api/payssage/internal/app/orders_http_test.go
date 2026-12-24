package app

import (
	"net/http"
	"testing"
	"uuid"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	"payssage/internal/fakes/mercadopago"
	webhookjobs "payssage/internal/features/webhooks/jobs"
	"payssage/models"
)

func (w *world) order(s shop, id string) (intent models.Intent) {
	w.t.Helper()
	w.call("GET", "/wallets/"+s.wallet+"/orders/"+id, nil).into(http.StatusOK, &intent)
	return intent
}

func TestOrders_LookUpCancelAndRefund(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	paid := w.checkout(s, newCard(s.seller, "paid", "card-1"))
	open := w.checkout(s, newPix(s.seller, "open"))
	if w.order(s, "paid").ID != paid.ID || w.order(s, "open").ID != open.ID {
		t.Fatal("an order found another's payment")
	}

	w.call("POST", "/wallets/"+s.wallet+"/orders/open/cancel", nil).is(http.StatusOK)
	w.call("POST", "/wallets/"+s.wallet+"/orders/paid/refunds", object{"idempotency_key": "1"}).is(http.StatusCreated)
	w.receive()
	if got := w.order(s, "open").Status; got != models.IntentStatusCancelled {
		t.Errorf("open = %s, want cancelled", got)
	}
	if got := w.order(s, "paid").Status; got != models.IntentStatusRefunded {
		t.Errorf("paid = %s, want refunded", got)
	}
	w.call("GET", "/wallets/"+s.wallet+"/orders/unknown", nil).problem(http.StatusNotFound, "not-found")
}

// The order ID grants nothing: it only counts inside a wallet the caller can
// already use.
func TestOrders_GrantNoAccess(t *testing.T) {
	w := newWorld(t)
	s, other := w.newShop(), w.newShop()
	w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	stranger := uuid.NewV7().String()
	for _, call := range []struct{ method, path string }{{"GET", ""}, {"POST", "/cancel"}, {"POST", "/refunds"}} {
		w.callAs(stranger, call.method, "/wallets/"+s.wallet+"/orders/order-1"+call.path, object{"idempotency_key": "1"}).is(http.StatusForbidden)
		w.call(call.method, "/wallets/"+other.wallet+"/orders/order-1"+call.path, object{"idempotency_key": "1"}).is(http.StatusNotFound)
	}
}

func TestOrders_AFailedOneIsTriedAgainForTheSameAmountOnly(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.mp.Next(mercadopago.NoMoney)
	w.checkout(s, newCard(s.seller, "order-1", "card-1"))

	cheaper := newCard(s.seller, "order-1", "card-2")
	cheaper["amount_cents"] = 1
	w.call("POST", "/wallets/"+s.wallet+"/intents", cheaper).problem(http.StatusConflict, "external-id-in-use")
	second := w.checkout(s, newCard(s.seller, "order-1", "card-3"))
	if second.Status != models.IntentStatusSucceeded || w.order(s, "order-1").ID != second.ID {
		t.Errorf("the second try is %s, want it paid and found by its order", second.Status)
	}
}

func TestWebhooks_CarryTheOrder(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.app.failing(true)
	w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	w.receive()
	w.app.failing(false)
	_, err := w.pool.Exec(t.Context(), `UPDATE webhook_deliveries SET attempts = 0, created_at = now() - interval '1 hour'`)
	if err != nil {
		t.Fatal(err)
	}
	w.runJob(libjobs.New(webhookjobs.RedriveJob, nil))
	event := w.app.last()
	var id string
	err = w.pool.QueryRow(t.Context(), `SELECT id FROM webhook_events WHERE event_type LIKE 'payment.%'`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if event["order_id"] != "order-1" || event["event_id"] != id || event["sandbox"] != false {
		t.Errorf("event = %v, want order-1, event %s and sandbox false", event, id)
	}
}
