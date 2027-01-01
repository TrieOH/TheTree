package intents_test

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

// Everything the app knows about the buyer reaches the provider, in its own
// words, and none of it stays in Payssage.
func TestFormat_BuyerIsPassedOnAndNotSaved(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	body := api.NewCard(s.Seller, "order-1", "card-1")
	body["card"].(api.Object)["installments"] = 2
	body["mercadopago"] = api.Object{"device_id": "device-1", "issuer_id": "24"}
	intent := w.Checkout(s, body)
	w.Receive()

	sent := w.MP.Requests("POST", "/v1/payments")[0]
	info := sent.Body["additional_info"].(api.Object)
	for name, c := range map[string]struct{ got, want any }{
		"document": {sent.Body["payer"].(api.Object)["identification"], api.Object{"type": "CPF", "number": "12345678909"}},
		"name":     {sent.Body["payer"].(api.Object)["last_name"], "da Silva Doe"},
		"phone":    {info["payer"].(api.Object)["phone"], api.Object{"area_code": "11", "number": "999998888"}},
		"address":  {info["payer"].(api.Object)["address"], api.Object{"zip_code": "01310-100", "street_name": "Av. Paulista", "street_number": "1000"}},
		"since":    {info["payer"].(api.Object)["registration_date"], "2025-01-02T03:04:05Z"},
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

	rows, err := w.DB.Pool.Query(t.Context(), `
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
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	if intent.Pix == nil || intent.Pix.QRCode == "" || intent.Pix.ExpiresAt == nil {
		t.Fatalf("pix = %+v, want its code and when it expires", intent.Pix)
	}
	w.Outcome(intent, mercadopago.Approved)
	w.Receive()
	if got := w.Intent(intent.ID.String()); got.Status != models.IntentStatusSucceeded || got.Pix != nil {
		t.Errorf("a paid Pix is %s and shows %+v, want nothing to pay", got.Status, got.Pix)
	}
}

// The buyer's bank asks them to confirm: the app gets the page to show.
func TestFormat_ThreeDSecure(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	body := api.NewCard(s.Seller, "order-1", "card-1")
	body["card"].(api.Object)["three_d_secure"] = true
	w.MP.Next(mercadopago.Challenge)
	intent := w.Checkout(s, body)
	if w.MP.Requests("POST", "/v1/payments")[0].Body["three_d_secure_mode"] != "optional" {
		t.Error("3-D Secure was not asked for")
	}
	if a := intent.NextAction; a == nil || a.Type != "three_d_secure" || a.URL == "" || a.Data["creq"] == "" {
		t.Fatalf("next_action = %+v, want the bank's page", a)
	}
	w.Outcome(intent, mercadopago.Approved)
	w.Receive()
	if got := w.Intent(intent.ID.String()); got.Status != models.IntentStatusSucceeded || got.NextAction != nil {
		t.Errorf("after confirming: %s, %+v; want succeeded and nothing to do", got.Status, got.NextAction)
	}
}

func TestFormat_WhatToDoAfterARefusal(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	for outcome, first := range map[mercadopago.Outcome]models.RefusalStep{
		mercadopago.WrongCode: models.RefusalCheckDetails, // answered as high risk, like production
		mercadopago.NoMoney:   models.RefusalTryAnotherCard,
	} {
		w.MP.Next(outcome)
		intent := w.Checkout(s, api.NewCard(s.Seller, string(outcome), string(outcome)))
		if len(intent.NextSteps) == 0 || intent.NextSteps[0] != first || !slices.Contains(intent.NextSteps, models.RefusalOfferPix) {
			t.Errorf("%s: next steps = %v, want %s first, and Pix", outcome, intent.NextSteps, first)
		}
	}
}

func TestFormat_Refused(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	for name, change := range map[string]func(api.Object){
		"no method":        func(b api.Object) { delete(b, "method") },
		"unknown method":   func(b api.Object) { b["method"] = "boleto" },
		"no buyer":         func(b api.Object) { delete(b, "buyer") },
		"no document":      func(b api.Object) { b["buyer"] = api.Object{"email": "b@example.com"} },
		"a short document": func(b api.Object) { b["buyer"].(api.Object)["document"] = "123" },
		"card on a Pix":    func(b api.Object) { b["card"] = api.Object{"token": "x"} },
		"card without one": func(b api.Object) { b["method"] = "card" },
	} {
		body := api.NewPix(s.Seller, "order-1")
		change(body)
		got := w.Call("POST", "/wallets/"+s.Wallet+"/intents", body)
		if got.Status != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400: %s", name, got.Status, got.Body)
		}
	}
	if n := len(w.MP.Requests("POST", "/v1/payments")); n != 0 {
		t.Errorf("%d payments reached the provider", n)
	}
}
