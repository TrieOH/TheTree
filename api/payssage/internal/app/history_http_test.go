package app

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"
	"uuid"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/models"
)

// orders are the order IDs a list of payments answers with.
func (w *world) orders(path string) (orders []string, next *uuid.UUID) {
	w.t.Helper()
	var page models.IntentPage
	w.call("GET", path, nil).into(http.StatusOK, &page)
	for _, p := range page.Items {
		orders = append(orders, *p.ExternalID)
	}
	return orders, page.NextCursor
}

func TestHistory_FiltersAndPages(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	list := "/wallets/" + s.wallet + "/intents"
	in := func(body object, group string) object { body["group"] = object{"id": group}; return body }
	w.checkout(s, in(newCard(s.seller, "1", "card-1"), "summer"))
	w.checkout(s, in(newPix(s.seller, "2"), "summer"))
	w.checkout(s, in(newPix(s.seller, "3"), "winter"))
	other := w.newShop() // nothing of this one shows up
	w.checkout(other, in(newCard(other.seller, "x", "card-x"), "summer"))

	now := url.QueryEscape(time.Now().Add(time.Minute).Format(time.RFC3339))
	for query, want := range map[string][]string{
		"":                                {"3", "2", "1"},
		"?group_id=summer":                {"2", "1"},
		"?group_id=summer&status=pending": {"2"},
		"?method=card":                    {"1"},
		"?seller_id=" + s.seller:          {"3", "2", "1"},
		"?seller_id=" + other.seller:      nil,
		"?sandbox=true":                   nil,
		"?donation=false&until=" + now:    {"3", "2", "1"},
		"?since=" + now:                   nil,
	} {
		if got, _ := w.orders(list + query); !slices.Equal(got, want) {
			t.Errorf("%q = %v, want %v", query, got, want)
		}
	}

	first, next := w.orders(list + "?limit=2")
	rest, end := w.orders(list + "?limit=2&cursor=" + next.String())
	if !slices.Equal(first, []string{"3", "2"}) || !slices.Equal(rest, []string{"1"}) || end != nil {
		t.Errorf("pages = %v and %v, then %v", first, rest, end)
	}
	if got, _ := w.orders("/intents?group_id=summer"); !slices.Equal(got, []string{"x", "2", "1"}) {
		t.Errorf("all my wallets = %v", got)
	}
	w.callAs(uuid.NewV7().String(), "GET", list, nil).is(http.StatusForbidden)

	var sellers struct{ Items []models.Seller }
	w.call("GET", "/wallets/"+s.wallet+"/sellers?group_id=winter", nil).into(http.StatusOK, &sellers)
	if len(sellers.Items) != 1 {
		t.Errorf("sellers of a group = %+v", sellers.Items)
	}
	w.call("GET", "/wallets/"+s.wallet+"/sellers?group_id=none", nil).into(http.StatusOK, &sellers)
	if len(sellers.Items) != 0 {
		t.Errorf("sellers of a group without sales = %+v", sellers.Items)
	}
}

func TestHistory_RefundsAndDisputes(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	wallet := "/wallets/" + s.wallet
	body := newCard(s.seller, "1", "card-1")
	body["group"] = object{"id": "summer"}
	refunded := w.checkout(s, body)
	disputed := w.checkout(s, newCard(s.seller, "2", "card-2"))
	w.call("POST", "/intents/"+refunded.ID.String()+"/refunds", object{"amount_cents": 1000, "idempotency_key": "1"}).is(http.StatusCreated)
	w.receive()
	w.outcome(disputed, mercadopago.Disputed)
	w.receive()

	var refunds models.RefundPage
	w.call("GET", wallet+"/refunds?group_id=summer&status=succeeded", nil).into(http.StatusOK, &refunds)
	if len(refunds.Items) != 1 || refunds.Items[0].AmountCents != 1000 {
		t.Errorf("refunds = %+v", refunds.Items)
	}
	w.call("GET", wallet+"/refunds?status=failed", nil).into(http.StatusOK, &refunds)
	if len(refunds.Items) != 0 {
		t.Errorf("failed refunds = %+v", refunds.Items)
	}
	var disputes models.DisputePage
	w.call("GET", wallet+"/disputes?status=opened", nil).into(http.StatusOK, &disputes)
	if len(disputes.Items) != 1 || disputes.Items[0].IntentID != disputed.ID {
		t.Errorf("disputes = %+v", disputes.Items)
	}
	w.call("GET", wallet+"/disputes?group_id=summer", nil).into(http.StatusOK, &disputes)
	if len(disputes.Items) != 0 {
		t.Errorf("disputes of the group = %+v", disputes.Items)
	}

	var events models.EventPage
	w.call("GET", wallet+"/webhooks/events?event_type=payment.succeeded&limit=1", nil).into(http.StatusOK, &events)
	if len(events.Items) != 1 || events.NextCursor == nil || *events.Items[0].IntentID != disputed.ID {
		t.Errorf("events = %+v, want the newest of two", events)
	}
}

func TestHistory_Timeline(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	key := w.newKey(s.wallet)
	intent := w.checkout(s, newPix(s.seller, "1"))
	w.receive()
	w.outcome(intent, mercadopago.Approved)
	w.receive()
	w.call("POST", "/intents/"+intent.ID.String()+"/refunds", object{"amount_cents": 1000, "idempotency_key": "1"}).is(http.StatusCreated)
	w.receive()

	var timeline struct{ Items []models.TimelineEntry }
	w.callKey(key.Key, "GET", "/intents/"+intent.ID.String()+"/timeline", nil).into(http.StatusOK, &timeline)
	what := make([]string, 0, len(timeline.Items))
	for _, e := range timeline.Items {
		what = append(what, e.What)
	}
	if !slices.Equal(what, []string{"created", "payment.pending", "payment.succeeded", "refund.requested", "refund.succeeded"}) {
		t.Fatalf("timeline = %v", what)
	}
	if asked, done := timeline.Items[3], timeline.Items[4]; asked.RequestedByID != w.owner.String() || *asked.AmountCents != 1000 || *done.RefundID != *asked.RefundID {
		t.Errorf("refund = %+v, then %+v", asked, done)
	}
}
