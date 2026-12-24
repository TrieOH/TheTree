package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"payssage/internal/fakes/mercadopago"
	"payssage/internal/fakes/script"
	"payssage/models"
)

var buyer = object{"email": "buyer@example.com", "identification_type": "CPF", "identification_number": "12345678909"}

// univentsCard and univentsPix are checkouts exactly as Univents sends them
// today. They must keep working until its rework.
func univentsCard(seller, order, token string) object {
	return object{
		"seller_id": seller, "currency": "BRL", "amount_cents": 5000, "external_id": order, "external_group": "edition-1",
		"metadata": object{"purchase_id": order, "edition_id": "edition-1"},
		"checkout_provider_data": object{
			"payer": buyer, "payment_method_id": "master", "token": token, "installments": 1, "issuer_id": "12749",
			"additional_info": object{"items": []object{{"title": "Ticket", "quantity": 2, "unit_price_cents": 2500}}},
		},
	}
}

func univentsPix(seller, order string) object {
	body := univentsCard(seller, order, "")
	body["checkout_provider_data"] = object{"payer": buyer, "payment_method_id": "pix"}
	return body
}

func (w *world) checkout(s shop, body object) (intent models.Intent) {
	w.t.Helper()
	w.call("POST", "/wallets/"+s.wallet+"/intents", body).into(http.StatusCreated, &intent)
	return intent
}

func (w *world) intent(id string) (intent models.Intent) {
	w.t.Helper()
	w.call("GET", "/intents/"+id, nil).into(http.StatusOK, &intent)
	return intent
}

func wantEvents(t *testing.T, w *world, want ...string) {
	t.Helper()
	if got := w.app.events(); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
}

// A card sale and its refund, from the seller's consent to the app's webhook.
func TestMercadoPago_CardSaleAndRefund(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()

	intent := w.checkout(s, univentsCard(s.seller, "order-1", "card-1"))
	if intent.Status != models.IntentStatusSucceeded {
		t.Fatalf("status = %s, want succeeded", intent.Status)
	}
	sent := w.mp.Requests("POST", "/v1/payments")[0]
	if sent.Body["application_fee"] != 2.5 || sent.Header.Get("X-Idempotency-Key") != intent.ID.String() {
		t.Errorf("sent fee %v and key %q, want 2.5 and the intent's ID", sent.Body["application_fee"], sent.Header.Get("X-Idempotency-Key"))
	}
	w.receive()
	wantEvents(t, w, "payment.succeeded")

	w.call("POST", "/intents/"+intent.ID.String()+"/refund", nil).is(http.StatusOK)
	w.receive()
	wantEvents(t, w, "payment.succeeded", "refund.succeeded", "payment.refunded")
	if got := w.intent(intent.ID.String()).Status; got != models.IntentStatusRefunded {
		t.Errorf("status = %s, want refunded", got)
	}
}

func TestMercadoPago_PixPaid(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()

	intent := w.checkout(s, univentsPix(s.seller, "order-1"))
	data := providerData(t, intent)
	if intent.Status != models.IntentStatusPending || data.PixQRCode == "" {
		t.Fatalf("intent = %s with QR %q, want pending with a QR code", intent.Status, data.PixQRCode)
	}
	w.receive()
	w.outcome(intent, mercadopago.Approved)
	w.receive()
	wantEvents(t, w, "payment.pending", "payment.succeeded")
}

func TestMercadoPago_Refusals(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()

	w.mp.Next(mercadopago.NoMoney)
	intent := w.checkout(s, univentsCard(s.seller, "order-1", "card-1"))
	if intent.Status != models.IntentStatusRejected || *intent.StatusDetail != models.StatusDetailInsufficientFunds {
		t.Errorf("intent = %s %v, want rejected for insufficient funds", intent.Status, intent.StatusDetail)
	}

	body := univentsCard(s.seller, "order-2", "card-1")
	w.call("POST", "/wallets/"+s.wallet+"/intents", body).problem(http.StatusBadRequest, "provider-rejected") // a token works once

	body = univentsPix(s.seller, "order-3")
	body["checkout_provider_data"].(object)["payer"] = object{"email": "b@example.com", "identification_type": "CPF", "identification_number": "11111111112"}
	w.call("POST", "/wallets/"+s.wallet+"/intents", body).problem(http.StatusBadRequest, "provider-rejected")
}

// The provider's answer is lost, but the card was charged. Asking again must
// find that charge, not make another.
func TestMercadoPago_LostAnswerChargesOnce(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()

	w.mp.Fail(mercadopago.OpCreate, script.Failure{Drop: true, AfterDoing: true})
	intent := w.checkout(s, univentsCard(s.seller, "order-1", "card-1"))
	if intent.Status != models.IntentStatusSucceeded {
		t.Fatalf("status = %s, want succeeded", intent.Status)
	}
	w.receive()
	wantEvents(t, w, "payment.succeeded")
}

func TestMercadoPago_ForgedWebhook(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.checkout(s, univentsCard(s.seller, "order-1", "card-1"))
	hook := w.hooks[0]
	hook.Header.Set("X-Signature", "ts=1,v1=00")
	w.send("POST", hook.URL, hook.Body, hook.Header).problem(http.StatusUnauthorized, "webhook-signature-mismatch")
}

func providerData(t *testing.T, intent models.Intent) (data models.MercadoPagoIntentData) {
	t.Helper()
	err := json.Unmarshal(intent.ProviderData, &data)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// outcome decides what happens to a payment that's already at the provider.
func (w *world) outcome(intent models.Intent, o mercadopago.Outcome) {
	w.t.Helper()
	id, err := strconv.ParseInt(providerData(w.t, intent).TransactionID, 10, 64)
	if err == nil {
		err = w.mp.Set(id, o)
	}
	if err != nil {
		w.t.Fatal(err)
	}
}
