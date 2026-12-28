package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/models"
	payssage "sdk/payssage"
)

func (w *world) endpoint(s shop) (endpoint models.WebhookEndpoint) {
	w.t.Helper()
	var list struct{ Items []models.WebhookEndpoint }
	w.call("GET", "/wallets/"+s.wallet+"/webhooks/endpoints", nil).into(http.StatusOK, &list)
	return list.Items[0]
}

func TestWebhookTools_OnlySomeEventsAndPause(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	path := "/webhooks/endpoints/" + w.endpoint(s).ID.String()
	w.call("PATCH", path, object{"event_types": []string{"refund.*", "payment.succeeded"}}).is(http.StatusOK)
	pix := w.checkout(s, newPix(s.seller, "pix"))
	w.receive() // payment.pending isn't wanted
	w.outcome(pix, mercadopago.Approved)
	w.receive()
	wantEvents(t, w, "payment.succeeded")

	w.call("PATCH", path, object{"paused": true}).is(http.StatusOK)
	w.refund(pix, object{"idempotency_key": "1"}).is(http.StatusCreated)
	w.receive()
	wantEvents(t, w, "payment.succeeded")
	w.call("PATCH", path, object{"paused": false}).is(http.StatusOK)
	w.jobs.run(t)
	wantEvents(t, w, "payment.succeeded", "refund.succeeded")

	w.call("PATCH", path, object{"url": "http://169.254.169.254/"}).problem(http.StatusBadRequest, "webhook-url-not-allowed")
}

func TestWebhookTools_TestAndResend(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	endpoint := w.endpoint(s)
	var delivery models.WebhookDelivery
	w.call("POST", "/webhooks/endpoints/"+endpoint.ID.String()+"/test", nil).into(http.StatusCreated, &delivery)
	w.jobs.run(t)
	if event := w.app.last(); event["event_type"] != "test" || event["sandbox"] != true {
		t.Fatalf("event = %v, want a test in sandbox", event)
	}
	first := w.app.last()["event_id"]
	w.call("POST", "/webhooks/deliveries/"+delivery.ID.String()+"/resend", nil).is(http.StatusOK)
	w.jobs.run(t)
	wantEvents(t, w, "test", "test")
	if w.app.last()["event_id"] != first {
		t.Error("the second one has another event_id")
	}
	stranger := uuid.NewV7().String()
	w.callAs(stranger, "POST", "/webhooks/deliveries/"+delivery.ID.String()+"/resend", nil).is(http.StatusForbidden)
	w.callAs(stranger, "POST", "/webhooks/endpoints/"+endpoint.ID.String()+"/secret", nil).is(http.StatusForbidden)
}

type seenEvents map[uuid.UUID]bool

func (s seenEvents) Seen(_ context.Context, id uuid.UUID) (bool, error) { return s[id], nil }
func (s seenEvents) MarkSeen(_ context.Context, id uuid.UUID) error     { s[id] = true; return nil }

// An app built only on the Go SDK, against the real Payssage: a sale, a
// refund, and webhooks whose secret changes on the way.
func TestSDK(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	key := w.newKey(s.wallet)
	w.call("PATCH", "/wallets/"+s.wallet+"/keys/"+key.ID.String(), object{"can_refund": true}).is(http.StatusOK)
	api := httptest.NewServer(w.handler)
	defer api.Close()
	client := payssage.New(payssage.Config{BaseURL: api.URL, APIKey: key.Key})
	wallet, seller := uuid.MustParse(s.wallet), uuid.MustParse(s.seller)

	var endpoint models.WebhookEndpoint
	w.call("POST", "/webhooks/endpoints/"+w.endpoint(s).ID.String()+"/secret", nil).into(http.StatusOK, &endpoint)
	var got []*payssage.Event
	app := httptest.NewServer(payssage.WebhookHandler(endpoint.Secret, seenEvents{}, func(_ context.Context, e *payssage.Event) error {
		got = append(got, e)
		return nil
	}))
	defer app.Close()
	w.call("PATCH", "/webhooks/endpoints/"+endpoint.ID.String(), object{"url": app.URL}).is(http.StatusOK)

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

	w.receive()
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
