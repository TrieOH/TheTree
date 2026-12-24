package app

import (
	"net/http"
	"testing"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	webhookjobs "payssage/internal/features/webhooks/jobs"
	"payssage/models"
)

func TestOldProviderMessagesGo(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, newCard(s.seller, "1", "card-1"))
	w.receive()
	w.call("POST", "/intents/"+intent.ID.String()+"/refunds", object{"idempotency_key": "all"}).is(http.StatusCreated)
	messages := `SELECT count(*) FROM webhook_events WHERE event_type LIKE 'payment.%' AND payload <> '{}'`
	_, err := w.pool.Exec(t.Context(), `UPDATE webhook_events SET payload = '{"payer":"ada"}' WHERE event_type LIKE 'payment.%'`)
	if err != nil {
		t.Fatal(err)
	}
	count := w.count(messages)
	age := func(days int) {
		_, err := w.pool.Exec(t.Context(), `UPDATE webhook_events SET received_at = now() - make_interval(days => $1)`, days)
		if err != nil {
			t.Fatal(err)
		}
		w.runJob(libjobs.New(webhookjobs.ForgetJob, nil))
	}
	age(89)
	if got := w.count(messages); count == 0 || got != count {
		t.Fatalf("%d of %d messages are left after 89 days, want all", got, count)
	}
	age(91)
	if got := w.count(messages); got != 0 {
		t.Errorf("%d messages are left after 91 days", got)
	}
	// The events are still there, and a refund's is ours.
	if n := w.count(`SELECT count(*) FROM webhook_events WHERE event_type = 'refund.succeeded' AND payload <> '{}'`); n != 1 {
		t.Error("the refund's event was emptied too")
	}
	var timeline struct{ Items []models.TimelineEntry }
	w.call("GET", "/intents/"+intent.ID.String()+"/timeline", nil).into(http.StatusOK, &timeline)
	if len(timeline.Items) != 5 {
		t.Errorf("timeline = %+v, want it whole", timeline.Items)
	}
}
