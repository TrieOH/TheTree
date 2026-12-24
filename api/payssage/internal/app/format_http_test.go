package app

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"payssage/internal/fakes/mercadopago"
	"payssage/models"
)

func fullBuyer() object {
	return object{
		"name": "Jane da Silva Doe", "email": "buyer@example.com", "document": "123.456.789-09", "phone": "+55 (11) 99999-8888",
		"address":        object{"postal_code": "01310-100", "street": "Av. Paulista", "number": "1000", "city": "Sao Paulo", "state": "SP"},
		"customer_since": "2025-01-02T03:04:05Z", "ip": "203.0.113.7",
	}
}

func newPix(seller, order string) object {
	return object{
		"seller_id": seller, "currency": "BRL", "amount_cents": 5000, "external_id": order,
		"method": "pix", "buyer": fullBuyer(),
	}
}

func newCard(seller, order, token string) object {
	body := newPix(seller, order)
	body["method"], body["card"] = "card", object{"token": token, "brand": "visa"}
	return body
}

// Everything the app knows about the buyer reaches the provider, in its own
// words, and none of it stays in Payssage.
func TestFormat_BuyerIsPassedOnAndNotSaved(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	body := newCard(s.seller, "order-1", "card-1")
	body["card"].(object)["installments"] = 2
	body["mercadopago"] = object{"device_id": "device-1", "issuer_id": "24"}
	intent := w.checkout(s, body)
	w.receive()

	sent := w.mp.Requests("POST", "/v1/payments")[0]
	info := sent.Body["additional_info"].(object)
	for name, c := range map[string]struct{ got, want any }{
		"document": {sent.Body["payer"].(object)["identification"], object{"type": "CPF", "number": "12345678909"}},
		"name":     {sent.Body["payer"].(object)["last_name"], "da Silva Doe"},
		"phone":    {info["payer"].(object)["phone"], object{"area_code": "11", "number": "999998888"}},
		"address":  {info["payer"].(object)["address"], object{"zip_code": "01310-100", "street_name": "Av. Paulista", "street_number": "1000"}},
		"since":    {info["payer"].(object)["registration_date"], "2025-01-02T03:04:05Z"},
		"ip":       {info["ip_address"], "203.0.113.7"},
		"brand":    {sent.Body["payment_method_id"], "visa"},
		"parts":    {sent.Body["installments"], 2.0},
		"issuer":   {sent.Body["issuer_id"], "24"},
		"device":   {sent.Header.Get("X-Meli-Session-Id"), "device-1"},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", name, c.got, c.want)
		}
	}

	rows, err := w.pool.Query(t.Context(), `
		SELECT to_jsonb(i)::text FROM intents i UNION ALL SELECT to_jsonb(e)::text FROM webhook_events e
		UNION ALL SELECT to_jsonb(d)::text FROM webhook_deliveries d`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var row string
		err = rows.Scan(&row)
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{"Jane", "buyer@example.com", "12345678909", "999998888", "Paulista", "203.0.113.7"} {
			if strings.Contains(row, private) {
				t.Errorf("%q was saved in %s", private, row)
			}
		}
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	if *intent.Method != models.PaymentMethodCard {
		t.Errorf("method = %s, want card", *intent.Method)
	}
}

func TestFormat_Pix(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, newPix(s.seller, "order-1"))
	if intent.Pix == nil || intent.Pix.QRCode == "" || intent.Pix.ExpiresAt == nil {
		t.Fatalf("pix = %+v, want its code and when it expires", intent.Pix)
	}
	w.outcome(intent, mercadopago.Approved)
	w.receive()
	if got := w.intent(intent.ID.String()); got.Status != models.IntentStatusSucceeded || got.Pix != nil {
		t.Errorf("a paid Pix is %s and shows %+v, want nothing to pay", got.Status, got.Pix)
	}
}

// The buyer's bank asks them to confirm: the app gets the page to show.
func TestFormat_ThreeDSecure(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	body := newCard(s.seller, "order-1", "card-1")
	body["card"].(object)["three_d_secure"] = true
	w.mp.Next(mercadopago.Challenge)
	intent := w.checkout(s, body)
	if w.mp.Requests("POST", "/v1/payments")[0].Body["three_d_secure_mode"] != "optional" {
		t.Error("3-D Secure was not asked for")
	}
	if a := intent.NextAction; a == nil || a.Type != "three_d_secure" || a.URL == "" || a.Data["creq"] == "" {
		t.Fatalf("next_action = %+v, want the bank's page", a)
	}
	w.outcome(intent, mercadopago.Approved)
	w.receive()
	if got := w.intent(intent.ID.String()); got.Status != models.IntentStatusSucceeded || got.NextAction != nil {
		t.Errorf("after confirming: %s, %+v; want succeeded and nothing to do", got.Status, got.NextAction)
	}
}

func TestFormat_WhatToDoAfterARefusal(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	for outcome, first := range map[mercadopago.Outcome]models.RefusalStep{
		mercadopago.WrongCode: models.RefusalCheckDetails, // answered as high risk, like production
		mercadopago.NoMoney:   models.RefusalTryAnotherCard,
	} {
		w.mp.Next(outcome)
		intent := w.checkout(s, newCard(s.seller, string(outcome), string(outcome)))
		if len(intent.NextSteps) == 0 || intent.NextSteps[0] != first || !slices.Contains(intent.NextSteps, models.RefusalOfferPix) {
			t.Errorf("%s: next steps = %v, want %s first, and Pix", outcome, intent.NextSteps, first)
		}
	}
}

func TestFormat_Refused(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	for name, change := range map[string]func(object){
		"no method":        func(b object) { delete(b, "method") },
		"unknown method":   func(b object) { b["method"] = "boleto" },
		"no buyer":         func(b object) { delete(b, "buyer") },
		"no document":      func(b object) { b["buyer"] = object{"email": "b@example.com"} },
		"a short document": func(b object) { b["buyer"].(object)["document"] = "123" },
		"card on a Pix":    func(b object) { b["card"] = object{"token": "x"} },
		"card without one": func(b object) { b["method"] = "card" },
		"both formats":     func(b object) { b["checkout_provider_data"] = object{"payment_method_id": "pix", "payer": buyer} },
	} {
		body := newPix(s.seller, "order-1")
		change(body)
		got := w.call("POST", "/wallets/"+s.wallet+"/intents", body)
		if got.Status != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400: %s", name, got.Status, got.Body)
		}
	}
	if n := len(w.mp.Requests("POST", "/v1/payments")); n != 0 {
		t.Errorf("%d payments reached the provider", n)
	}
}
