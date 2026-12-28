package intents_test

import (
	"net/http"
	"testing"
	"uuid"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

func order(w *api.API, s api.Shop, id string) (intent models.Intent) {
	w.T.Helper()
	w.Call("GET", "/wallets/"+s.Wallet+"/orders/"+id, nil).Into(http.StatusOK, &intent)
	return intent
}

func TestOrders_LookUpCancelAndRefund(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	paid := w.Checkout(s, api.NewCard(s.Seller, "paid", "card-1"))
	open := w.Checkout(s, api.NewPix(s.Seller, "open"))
	if order(w, s, "paid").ID != paid.ID || order(w, s, "open").ID != open.ID {
		t.Fatal("an order found another's payment")
	}

	w.Call("POST", "/wallets/"+s.Wallet+"/orders/open/cancel", nil).Is(http.StatusOK)
	w.Call("POST", "/wallets/"+s.Wallet+"/orders/paid/refunds", api.Object{"idempotency_key": "1"}).Is(http.StatusCreated)
	w.Receive()
	if got := order(w, s, "open").Status; got != models.IntentStatusCancelled {
		t.Errorf("open = %s, want cancelled", got)
	}
	if got := order(w, s, "paid").Status; got != models.IntentStatusRefunded {
		t.Errorf("paid = %s, want refunded", got)
	}
	w.Call("GET", "/wallets/"+s.Wallet+"/orders/unknown", nil).Problem(http.StatusNotFound, "not-found")
}

// The order ID grants nothing: it only counts inside a wallet the caller can
// already use.
func TestOrders_GrantNoAccess(t *testing.T) {
	w := api.New(t)
	s, other := w.NewShop(), w.NewShop()
	w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	stranger := uuid.NewV7().String()
	for _, call := range []struct{ method, path string }{{"GET", ""}, {"POST", "/cancel"}, {"POST", "/refunds"}} {
		w.CallAs(stranger, call.method, "/wallets/"+s.Wallet+"/orders/order-1"+call.path, api.Object{"idempotency_key": "1"}).Is(http.StatusForbidden)
		w.Call(call.method, "/wallets/"+other.Wallet+"/orders/order-1"+call.path, api.Object{"idempotency_key": "1"}).Is(http.StatusNotFound)
	}
}

func TestOrders_AFailedOneIsTriedAgainForTheSameAmountOnly(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.MP.Next(mercadopago.NoMoney)
	w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))

	cheaper := api.NewCard(s.Seller, "order-1", "card-2")
	cheaper["amount_cents"] = 1
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", cheaper).Problem(http.StatusConflict, "external-id-in-use")
	second := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-3"))
	if second.Status != models.IntentStatusSucceeded || order(w, s, "order-1").ID != second.ID {
		t.Errorf("the second try is %s, want it paid and found by its order", second.Status)
	}
}

func TestWebhooks_CarryTheOrder(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.App.Failing(true)
	w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	w.Receive()
	w.App.Failing(false)
	_, err := w.Pool.Exec(t.Context(), `UPDATE webhook_deliveries SET attempts = 0, created_at = now() - interval '1 hour'`)
	if err != nil {
		t.Fatal(err)
	}
	w.RunJob("webhook.redrive", nil)
	event := w.App.Last()
	var id string
	err = w.Pool.QueryRow(t.Context(), `SELECT id FROM webhook_events WHERE event_type LIKE 'payment.%'`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if event["order_id"] != "order-1" || event["event_id"] != id || event["sandbox"] != false {
		t.Errorf("event = %v, want order-1, event %s and sandbox false", event, id)
	}
}
