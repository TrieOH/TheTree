package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/models"
)

func FullBuyer() Object {
	return Object{
		"name": "Jane da Silva Doe", "email": "buyer@example.com", "document": "123.456.789-09", "phone": "+55 (11) 99999-8888",
		"address":        Object{"postal_code": "01310-100", "street": "Av. Paulista", "number": "1000", "city": "Sao Paulo", "state": "SP"},
		"customer_since": "2025-01-02T03:04:05Z", "ip": "203.0.113.7",
	}
}

func NewPix(seller, order string) Object {
	return Object{
		"seller_id": seller, "currency": "BRL", "amount_cents": 5000, "external_id": order,
		"method": "pix", "buyer": FullBuyer(),
	}
}

func NewCard(seller, order, token string) Object {
	body := NewPix(seller, order)
	body["method"], body["card"] = "card", Object{"token": token, "brand": "visa"}
	return body
}

func (w *API) Checkout(s Shop, body Object) (intent models.Intent) {
	w.T.Helper()
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", body).Into(http.StatusCreated, &intent)
	return intent
}

func (w *API) Intent(id string) (intent models.Intent) {
	w.T.Helper()
	w.Call("GET", "/intents/"+id, nil).Into(http.StatusOK, &intent)
	return intent
}

func WantEvents(t *testing.T, w *API, want ...string) {
	t.Helper()
	if got := w.App.Events(); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
}

func ProviderData(t *testing.T, intent models.Intent) (data models.MercadoPagoIntentData) {
	t.Helper()
	err := json.Unmarshal(intent.ProviderData, &data)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Outcome decides what happens to a payment that's already at the provider.
func (w *API) Outcome(intent models.Intent, o mercadopago.Outcome) {
	w.T.Helper()
	id, err := strconv.ParseInt(ProviderData(w.T, intent).TransactionID, 10, 64)
	if err == nil {
		err = w.MP.Set(id, o)
	}
	if err != nil {
		w.T.Fatal(err)
	}
}

// NewOrder is a paid card order of R$ 50: two tickets and a shirt.
func (w *API) NewOrder(s Shop) models.Intent {
	w.T.Helper()
	body := NewCard(s.Seller, "order-1", "card-1")
	body["items"] = []Object{
		{"item_id": "ticket", "name": "Ticket", "quantity": 2, "unit_price_cents": 2000},
		{"item_id": "shirt", "name": "Shirt", "quantity": 1, "unit_price_cents": 1000},
	}
	return w.Checkout(s, body)
}

func (w *API) Refund(intent models.Intent, body Object) Answer {
	w.T.Helper()
	return w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", body)
}

// PassDeadline moves a payment's deadline into the past and runs its check.
func (w *API) PassDeadline(intent models.Intent) {
	w.T.Helper()
	_, err := w.DB.Pool.Exec(w.T.Context(), `UPDATE intents SET expires_at = now() - interval '1 minute' WHERE id = $1`, intent.ID)
	if err != nil {
		w.T.Fatal(err)
	}
	w.Jobs.Work(w.T, "payment.check")
}

func (w *API) Disputes(intent models.Intent) []models.Dispute {
	w.T.Helper()
	var list struct{ Items []models.Dispute }
	w.Call("GET", "/intents/"+intent.ID.String()+"/disputes", nil).Into(http.StatusOK, &list)
	return list.Items
}

// TryCards has n cards refused, for the order each number gives, and answers
// how the last one went.
func (w *API) TryCards(s Shop, n int, order func(int) string, buyer Object) (last Answer) {
	w.T.Helper()
	for i := range n {
		w.MP.Next(mercadopago.HighRisk)
		body := NewCard(s.Seller, order(i), order(i)+strconv.Itoa(i))
		body["buyer"] = buyer
		last = w.Call("POST", "/wallets/"+s.Wallet+"/intents", body)
	}
	return last
}

func (w *API) SwitchSandbox(wallet string, on bool) {
	w.T.Helper()
	w.Call("PATCH", "/wallets/"+wallet+"/sandbox", Object{"sandbox": on}).Is(http.StatusNoContent)
}
