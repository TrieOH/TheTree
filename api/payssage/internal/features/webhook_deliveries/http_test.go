package webhook_deliveries_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/testsetup/api"
	"payssage/models"
	payssage "sdk/payssage"
)

func firstEndpoint(w *api.API, s api.Shop) (endpoint models.WebhookEndpoint) {
	w.T.Helper()
	var list struct{ Items []models.WebhookEndpoint }
	w.Call("GET", "/wallets/"+s.Wallet+"/webhooks/endpoints", nil).Into(http.StatusOK, &list)
	return list.Items[0]
}

func TestWebhookTools_OnlySomeEventsAndPause(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	path := "/webhooks/endpoints/" + firstEndpoint(w, s).ID.String()
	w.Call("PATCH", path, api.Object{"event_types": []string{"refund.*", "payment.succeeded"}}).Is(http.StatusOK)
	pix := w.Checkout(s, api.NewPix(s.Seller, "pix"))
	w.Receive() // payment.pending isn't wanted
	w.Outcome(pix, mercadopago.Approved)
	w.Receive()
	api.WantEvents(t, w, "payment.succeeded")

	w.Call("PATCH", path, api.Object{"paused": true}).Is(http.StatusOK)
	w.Refund(pix, api.Object{"idempotency_key": "1"}).Is(http.StatusCreated)
	w.Receive()
	api.WantEvents(t, w, "payment.succeeded")
	w.Call("PATCH", path, api.Object{"paused": false}).Is(http.StatusOK)
	w.Jobs.Work(t)
	api.WantEvents(t, w, "payment.succeeded", "refund.succeeded")

	w.Call("PATCH", path, api.Object{"url": "http://169.254.169.254/"}).Problem(http.StatusBadRequest, "webhook-url-not-allowed")
}

func TestWebhookTools_TestAndResend(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	endpoint := firstEndpoint(w, s)
	var delivery models.WebhookDelivery
	w.Call("POST", "/webhooks/endpoints/"+endpoint.ID.String()+"/test", nil).Into(http.StatusCreated, &delivery)
	w.Jobs.Work(t)
	if event := w.App.Last(); event["event_type"] != "test" || event["sandbox"] != true {
		t.Fatalf("event = %v, want a test in sandbox", event)
	}
	first := w.App.Last()["event_id"]
	w.Call("POST", "/webhooks/deliveries/"+delivery.ID.String()+"/resend", nil).Is(http.StatusOK)
	w.Jobs.Work(t)
	api.WantEvents(t, w, "test", "test")
	if w.App.Last()["event_id"] != first {
		t.Error("the second one has another event_id")
	}
	stranger := uuid.NewV7().String()
	w.CallAs(stranger, "POST", "/webhooks/deliveries/"+delivery.ID.String()+"/resend", nil).Is(http.StatusForbidden)
	w.CallAs(stranger, "POST", "/webhooks/endpoints/"+endpoint.ID.String()+"/secret", nil).Is(http.StatusForbidden)
}

type seenEvents map[uuid.UUID]bool

func (s seenEvents) Seen(_ context.Context, id uuid.UUID) (bool, error) { return s[id], nil }
func (s seenEvents) MarkSeen(_ context.Context, id uuid.UUID) error     { s[id] = true; return nil }

// An app built only on the Go SDK, against the real Payssage: a sale, a
// refund, and webhooks whose secret changes on the way.
func TestSDK(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	key := w.NewKey(s.Wallet)
	w.Call("PATCH", "/wallets/"+s.Wallet+"/keys/"+key.ID.String(), api.Object{"can_refund": true}).Is(http.StatusOK)
	srv := httptest.NewServer(w.Handler)
	defer srv.Close()
	client := payssage.New(payssage.Config{BaseURL: srv.URL, APIKey: key.Key})
	wallet, seller := uuid.MustParse(s.Wallet), uuid.MustParse(s.Seller)

	var endpoint models.WebhookEndpoint
	w.Call("POST", "/webhooks/endpoints/"+firstEndpoint(w, s).ID.String()+"/secret", nil).Into(http.StatusOK, &endpoint)
	var got []*payssage.Event
	app := httptest.NewServer(payssage.WebhookHandler(endpoint.Secret, seenEvents{}, func(_ context.Context, e *payssage.Event) error {
		got = append(got, e)
		return nil
	}))
	defer app.Close()
	w.Call("PATCH", "/webhooks/endpoints/"+endpoint.ID.String(), api.Object{"url": app.URL}).Is(http.StatusOK)

	intent, err := client.Checkout(t.Context(), wallet, payssage.CreateIntentRequest{
		SellerID: seller, Currency: "BRL", AmountCents: 5000, ExternalID: new("order-1"),
		Method: payssage.PaymentMethodCard, Card: &payssage.Card{Token: "card-1", Brand: "visa"},
		Buyer: &payssage.Buyer{Name: "Jane Doe", Email: "b@example.com", Document: "12345678909"},
		Items: []payssage.Item{{Name: "Shirt", Quantity: 2, UnitPriceCents: 2500}},
	})
	if err != nil || intent.Status != payssage.IntentStatusSucceeded || len(intent.Items) != 1 {
		t.Fatalf("intent = %+v, %v", intent, err)
	}
	refund, err := client.RefundOrder(t.Context(), wallet, "order-1", payssage.RefundRequest{
		Items: []payssage.RefundItem{{ItemID: *intent.Items[0].ID, Quantity: 1}}, IdempotencyKey: "1",
	})
	if err != nil || refund.AmountCents != 2500 {
		t.Fatalf("refund = %+v, %v", refund, err)
	}
	order, err := client.GetOrder(t.Context(), wallet, "order-1")
	if err != nil || order.RefundedCents != 2500 {
		t.Fatalf("order = %+v, %v", order, err)
	}
	_, err = client.GetOrder(t.Context(), wallet, "nothing")
	if !payssage.IsNotFound(err) || errors.Is(err, payssage.ErrWebhookSignature) {
		t.Errorf("err = %v, want not found", err)
	}

	w.Receive()
	if len(got) != 2 || *got[0].OrderID != "order-1" {
		t.Fatalf("got %d events, want the sale and the refund", len(got))
	}
	for _, event := range got {
		if status, ok := event.PaymentStatus(); ok {
			if status != payssage.IntentStatusSucceeded {
				t.Errorf("status = %s", status)
			}
			continue
		}
		told, err := event.Refund()
		if err != nil || told.ID != refund.ID {
			t.Errorf("refund event = %+v, %v", told, err)
		}
	}
}
