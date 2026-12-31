package webhook_events_test

import (
	"net/http"
	"testing"

	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestOldProviderMessagesGo(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewCard(s.Seller, "1", "card-1"))
	w.Receive()
	w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
	messages := `SELECT count(*) FROM webhook_events WHERE event_type LIKE 'payment.%' AND payload <> '{}'`
	_, err := w.DB.Pool.Exec(t.Context(), `UPDATE webhook_events SET payload = '{"payer":"ada"}' WHERE event_type LIKE 'payment.%'`)
	if err != nil {
		t.Fatal(err)
	}
	count := w.Count(messages)
	age := func(days int) {
		_, err := w.DB.Pool.Exec(t.Context(), `UPDATE webhook_events SET received_at = now() - make_interval(days => $1)`, days)
		if err != nil {
			t.Fatal(err)
		}
		w.RunJob("webhook.forget", nil)
	}
	age(89)
	if got := w.Count(messages); count == 0 || got != count {
		t.Fatalf("%d of %d messages are left after 89 days, want all", got, count)
	}
	age(91)
	if got := w.Count(messages); got != 0 {
		t.Errorf("%d messages are left after 91 days", got)
	}
	// The events are still there, and a refund's is ours.
	if n := w.Count(`SELECT count(*) FROM webhook_events WHERE event_type = 'refund.succeeded' AND payload <> '{}'`); n != 1 {
		t.Error("the refund's event was emptied too")
	}
	var timeline struct{ Items []models.TimelineEntry }
	w.Call("GET", "/intents/"+intent.ID.String()+"/timeline", nil).Into(http.StatusOK, &timeline)
	if len(timeline.Items) != 5 {
		t.Errorf("timeline = %+v, want it whole", timeline.Items)
	}
}
