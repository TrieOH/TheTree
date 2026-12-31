package intents_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"
	"uuid"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

// orders are the order IDs a list of payments answers with.
func orders(w *api.API, path string) (orders []string, next *uuid.UUID) {
	w.T.Helper()
	var page models.IntentPage
	w.Call("GET", path, nil).Into(http.StatusOK, &page)
	for _, p := range page.Items {
		orders = append(orders, *p.ExternalID)
	}
	return orders, page.NextCursor
}

func TestHistory_FiltersAndPages(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	list := "/wallets/" + s.Wallet + "/intents"
	in := func(body api.Object, group string) api.Object { body["group"] = api.Object{"id": group}; return body }
	w.Checkout(s, in(api.NewCard(s.Seller, "1", "card-1"), "summer"))
	w.Checkout(s, in(api.NewPix(s.Seller, "2"), "summer"))
	w.Checkout(s, in(api.NewPix(s.Seller, "3"), "winter"))
	other := w.NewShop() // nothing of this one shows up
	w.Checkout(other, in(api.NewCard(other.Seller, "x", "card-x"), "summer"))

	now := url.QueryEscape(time.Now().Add(time.Minute).Format(time.RFC3339))
	for query, want := range map[string][]string{
		"":                                {"3", "2", "1"},
		"?group_id=summer":                {"2", "1"},
		"?group_id=summer&status=pending": {"2"},
		"?method=card":                    {"1"},
		"?seller_id=" + s.Seller:          {"3", "2", "1"},
		"?seller_id=" + other.Seller:      nil,
		"?sandbox=true":                   nil,
		"?donation=false&until=" + now:    {"3", "2", "1"},
		"?since=" + now:                   nil,
	} {
		if got, _ := orders(w, list+query); !slices.Equal(got, want) {
			t.Errorf("%q = %v, want %v", query, got, want)
		}
	}

	first, next := orders(w, list+"?limit=2")
	rest, end := orders(w, list+"?limit=2&cursor="+next.String())
	if !slices.Equal(first, []string{"3", "2"}) || !slices.Equal(rest, []string{"1"}) || end != nil {
		t.Errorf("pages = %v and %v, then %v", first, rest, end)
	}
	if got, _ := orders(w, "/intents?group_id=summer"); !slices.Equal(got, []string{"x", "2", "1"}) {
		t.Errorf("all my wallets = %v", got)
	}
	w.CallAs(uuid.NewV7().String(), "GET", list, nil).Is(http.StatusForbidden)

	var sellers struct{ Items []models.Seller }
	w.Call("GET", "/wallets/"+s.Wallet+"/sellers?group_id=winter", nil).Into(http.StatusOK, &sellers)
	if len(sellers.Items) != 1 {
		t.Errorf("sellers of a group = %+v", sellers.Items)
	}
	w.Call("GET", "/wallets/"+s.Wallet+"/sellers?group_id=none", nil).Into(http.StatusOK, &sellers)
	if len(sellers.Items) != 0 {
		t.Errorf("sellers of a group without sales = %+v", sellers.Items)
	}
}

func TestHistory_RefundsAndDisputes(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	wallet := "/wallets/" + s.Wallet
	body := api.NewCard(s.Seller, "1", "card-1")
	body["group"] = api.Object{"id": "summer"}
	refunded := w.Checkout(s, body)
	disputed := w.Checkout(s, api.NewCard(s.Seller, "2", "card-2"))
	w.Call("POST", "/intents/"+refunded.ID.String()+"/refunds", api.Object{"amount_cents": 1000, "idempotency_key": "1"}).Is(http.StatusCreated)
	w.Receive()
	w.Outcome(disputed, mercadopago.Disputed)
	w.Receive()

	var refunds models.RefundPage
	w.Call("GET", wallet+"/refunds?group_id=summer&status=succeeded", nil).Into(http.StatusOK, &refunds)
	if len(refunds.Items) != 1 || refunds.Items[0].AmountCents != 1000 {
		t.Errorf("refunds = %+v", refunds.Items)
	}
	w.Call("GET", wallet+"/refunds?status=failed", nil).Into(http.StatusOK, &refunds)
	if len(refunds.Items) != 0 {
		t.Errorf("failed refunds = %+v", refunds.Items)
	}
	var disputes models.DisputePage
	w.Call("GET", wallet+"/disputes?status=opened", nil).Into(http.StatusOK, &disputes)
	if len(disputes.Items) != 1 || disputes.Items[0].IntentID != disputed.ID {
		t.Errorf("disputes = %+v", disputes.Items)
	}
	w.Call("GET", wallet+"/disputes?group_id=summer", nil).Into(http.StatusOK, &disputes)
	if len(disputes.Items) != 0 {
		t.Errorf("disputes of the group = %+v", disputes.Items)
	}

	var events models.EventPage
	w.Call("GET", wallet+"/webhooks/events?event_type=payment.succeeded&limit=1", nil).Into(http.StatusOK, &events)
	if len(events.Items) != 1 || events.NextCursor == nil || *events.Items[0].IntentID != disputed.ID {
		t.Errorf("events = %+v, want the newest of two", events)
	}
}

func TestHistory_Timeline(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	key := w.NewKey(s.Wallet)
	intent := w.Checkout(s, api.NewPix(s.Seller, "1"))
	w.Receive()
	w.Outcome(intent, mercadopago.Approved)
	w.Receive()
	w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"amount_cents": 1000, "idempotency_key": "1"}).Is(http.StatusCreated)
	w.Receive()

	var timeline struct{ Items []models.TimelineEntry }
	w.CallKey(key.Key, "GET", "/intents/"+intent.ID.String()+"/timeline", nil).Into(http.StatusOK, &timeline)
	what := make([]string, 0, len(timeline.Items))
	for _, e := range timeline.Items {
		what = append(what, e.What)
	}
	if !slices.Equal(what, []string{"created", "payment.pending", "payment.succeeded", "refund.requested", "refund.succeeded"}) {
		t.Fatalf("timeline = %v", what)
	}
	if asked, done := timeline.Items[3], timeline.Items[4]; asked.RequestedByID != w.Owner.String() || *asked.AmountCents != 1000 || *done.RefundID != *asked.RefundID {
		t.Errorf("refund = %+v, then %+v", asked, done)
	}
}
