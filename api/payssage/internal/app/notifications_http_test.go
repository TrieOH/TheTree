package app

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"payssage/internal/fakes/mercadopago"
	webhookjobs "payssage/internal/features/webhooks/jobs"
	"payssage/models"
)

func (w *world) notifications(person uuid.UUID, query string) (list models.NotificationList) {
	w.t.Helper()
	w.callAs(person.String(), "GET", "/me/notifications"+query, nil).into(http.StatusOK, &list)
	return list
}

func TestNotifications_ADispute(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	w.receive()
	w.outcome(intent, mercadopago.Disputed)
	w.receive()
	w.outcome(intent, mercadopago.Disputed) // told twice
	w.receive()

	list := w.notifications(w.owner, "")
	if len(list.Items) != 1 || list.UnreadCount != 1 || list.Items[0].Kind != models.NotificationDisputeOpened || list.Items[0].ReferenceID != intent.ID {
		t.Fatalf("notifications = %+v, want the dispute, once", list)
	}
	mail := w.mail.to(w.owner)
	if len(mail) != 1 || !strings.Contains(mail[0], "was disputed") || !strings.Contains(mail[0], "https://app.payssage.test") {
		t.Fatalf("mail = %q, want one about the dispute", mail)
	}
	if strings.Contains(mail[0], "ada@") {
		t.Errorf("the mail has the buyer in it: %s", mail[0])
	}

	// Nobody reads another's.
	stranger, read := uuid.NewV7(), "/me/notifications/"+list.Items[0].ID.String()+"/read"
	w.callAs(stranger.String(), "POST", read, nil).is(http.StatusNotFound)
	if got := w.notifications(stranger, ""); len(got.Items) != 0 {
		t.Errorf("a stranger sees %+v", got)
	}
	w.call("POST", read, nil).is(http.StatusNoContent)
	if got := w.notifications(w.owner, "?unread=true"); len(got.Items) != 0 || got.UnreadCount != 0 {
		t.Errorf("unread = %+v, want none", got)
	}
}

func TestNotifications_WhoHears(t *testing.T) {
	w := newWorld(t)
	var org models.Organization
	w.call("POST", "/organizations", object{"name": "Shows", "slug": "shows"}).into(http.StatusCreated, &org)
	s := shop{wallet: w.id(w.call("POST", "/wallets", object{"name": "Main", "organization_id": org.ID}))}
	w.newCollector(s.wallet, "client-org")
	s.seller = w.connect(s.wallet, 9000000500)
	admin, member := uuid.NewV7(), uuid.NewV7()
	for person, role := range map[uuid.UUID]string{admin: "admin", member: "member"} {
		_, err := w.pool.Exec(t.Context(), `INSERT INTO org_members (organization_id, member_id, role) VALUES ($1, $2, $3)`, org.ID, person, role)
		if err != nil {
			t.Fatal(err)
		}
	}
	dispute := func(order string) {
		intent := w.checkout(s, newCard(s.seller, order, order))
		w.receive()
		w.outcome(intent, mercadopago.Disputed)
		w.receive()
	}
	heard := func(person uuid.UUID, want int) {
		t.Helper()
		if got := len(w.mail.to(person)); got != want {
			t.Errorf("%s got %d emails, want %d", person, got, want)
		}
	}
	dispute("1")
	heard(w.owner, 1)
	heard(admin, 1)
	heard(member, 0)

	w.call("PATCH", "/wallets/"+s.wallet+"/settings", object{"notify": "owner"}).is(http.StatusOK)
	dispute("2")
	heard(w.owner, 2)
	heard(admin, 1)
}

func TestNotifications_SellerAndWebhooks(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.app.failing(true)
	w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	w.receive()
	w.giveUpDeliveries()
	w.mp.Disconnect(9000000002, "client-"+s.wallet)
	w.receive()
	w.giveUpDeliveries() // another failure, on the same day

	kinds := map[models.NotificationKind]int{}
	for _, n := range w.notifications(w.owner, "").Items {
		kinds[n.Kind]++
	}
	if len(kinds) != 2 || kinds[models.NotificationWebhookFailing] != 1 || kinds[models.NotificationSellerDisconnected] != 1 {
		t.Errorf("notifications = %v, want one of each", kinds)
	}
}

func TestNotifications_ManyRefundsAndPages(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	for i := range 20 {
		intent := w.checkout(s, newCard(s.seller, strconv.Itoa(i), strconv.Itoa(i)))
		if i < 5 {
			w.call("POST", "/intents/"+intent.ID.String()+"/refund", nil).is(http.StatusOK)
			w.receive()
		}
	}
	if got := w.notifications(w.owner, ""); len(got.Items) != 0 {
		t.Fatalf("notifications = %+v, want none before there are enough sales", got.Items)
	}
	for i := range 2 {
		w.call("POST", "/wallets/"+s.wallet+"/orders/"+strconv.Itoa(10+i)+"/refunds", object{"idempotency_key": "k"}).is(http.StatusCreated)
		w.receive()
	}
	if got := w.notifications(w.owner, ""); len(got.Items) != 1 || got.Items[0].Kind != models.NotificationHighRefunds || got.Items[0].ReferenceID.String() != s.seller {
		t.Fatalf("notifications = %+v, want one about the seller", got.Items)
	}

	_, err := w.pool.Exec(t.Context(), `INSERT INTO notifications (actor_id, kind, reference_id, details) SELECT $1, 'dispute_opened', gen_random_uuid(), '{"name":"x"}' FROM generate_series(1, 4)`, w.owner)
	if err != nil {
		t.Fatal(err)
	}
	first := w.notifications(w.owner, "?limit=3")
	rest := w.notifications(w.owner, "?limit=3&cursor="+first.NextCursor.String())
	if len(first.Items) != 3 || len(rest.Items) != 2 || rest.NextCursor != nil {
		t.Errorf("pages of %d and %d, want 3 and 2", len(first.Items), len(rest.Items))
	}
}

// giveUpDeliveries is what the queue does once a delivery ran out of tries.
func (w *world) giveUpDeliveries() {
	w.t.Helper()
	var pending []uuid.UUID
	err := w.pool.QueryRow(w.t.Context(), `SELECT array_agg(id) FROM webhook_deliveries WHERE status = 'pending'`).Scan(&pending)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, id := range pending {
		w.runJob(webhookjobs.FailWebhookDeliveryArgs{DeliveryID: id})
	}
}
