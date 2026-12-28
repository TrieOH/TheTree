package mercado_pago_test

import (
	"net/http"
	"testing"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/providers/fakes/script"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

// A card sale and its refund, from the seller's consent to the app's webhook.
func TestMercadoPago_CardSaleAndRefund(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()

	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	if intent.Status != models.IntentStatusSucceeded {
		t.Fatalf("status = %s, want succeeded", intent.Status)
	}
	sent := w.MP.Requests("POST", "/v1/payments")[0]
	if sent.Body["application_fee"] != 2.5 || sent.Header.Get("X-Idempotency-Key") != intent.ID.String() {
		t.Errorf("sent fee %v and key %q, want 2.5 and the intent's ID", sent.Body["application_fee"], sent.Header.Get("X-Idempotency-Key"))
	}
	w.Receive()
	api.WantEvents(t, w, "payment.succeeded")

	w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
	w.Receive()
	api.WantEvents(t, w, "payment.succeeded", "refund.succeeded", "payment.refunded")
	if got := w.Intent(intent.ID.String()).Status; got != models.IntentStatusRefunded {
		t.Errorf("status = %s, want refunded", got)
	}
}

func TestMercadoPago_PixPaid(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()

	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	data := api.ProviderData(t, intent)
	if intent.Status != models.IntentStatusPending || data.PixQRCode == "" {
		t.Fatalf("intent = %s with QR %q, want pending with a QR code", intent.Status, data.PixQRCode)
	}
	w.Receive()
	w.Outcome(intent, mercadopago.Approved)
	w.Receive()
	api.WantEvents(t, w, "payment.pending", "payment.succeeded")
}

func TestMercadoPago_Refusals(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()

	w.MP.Next(mercadopago.NoMoney)
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	if intent.Status != models.IntentStatusRejected || *intent.StatusDetail != models.StatusDetailInsufficientFunds {
		t.Errorf("intent = %s %v, want rejected for insufficient funds", intent.Status, intent.StatusDetail)
	}

	body := api.NewCard(s.Seller, "order-2", "card-1")
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", body).Problem(http.StatusBadRequest, "provider-rejected") // a token works once

	body = api.NewPix(s.Seller, "order-3")
	body["buyer"] = api.Object{"email": "b@example.com", "document": "11111111112"}
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", body).Problem(http.StatusBadRequest, "provider-rejected")
}

// The provider's answer is lost, but the card was charged. Asking again must
// find that charge, not make another.
func TestMercadoPago_LostAnswerChargesOnce(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()

	w.MP.Fail(mercadopago.OpCreate, script.Failure{Drop: true, AfterDoing: true})
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	if intent.Status != models.IntentStatusSucceeded {
		t.Fatalf("status = %s, want succeeded", intent.Status)
	}
	w.Receive()
	api.WantEvents(t, w, "payment.succeeded")
}

func TestMercadoPago_ForgedWebhook(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	hook := w.Hooks[0]
	hook.Header.Set("X-Signature", "ts=1,v1=00")
	w.Send("POST", hook.URL, hook.Body, hook.Header).Problem(http.StatusUnauthorized, "webhook-signature-mismatch")
}
