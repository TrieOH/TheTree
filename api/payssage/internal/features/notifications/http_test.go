package notifications_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/testsetup/api"
	"payssage/models"

	libjobs "github.com/TrieOH/ts/kit/jobs"
)

func TestNotifications_ADispute(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	w.Receive()
	w.Outcome(intent, mercadopago.Disputed)
	w.Receive()
	w.Outcome(intent, mercadopago.Disputed) // told twice
	w.Receive()

	list := w.Notifications(w.Owner, "")
	if len(list.Items) != 1 || list.UnreadCount != 1 || list.Items[0].Kind != models.NotificationDisputeOpened || list.Items[0].ReferenceID != intent.ID {
		t.Fatalf("notifications = %+v, want the dispute, once", list)
	}
	mail := w.Mail.To(w.Owner)
	if len(mail) != 1 || !strings.Contains(mail[0], "was disputed") || !strings.Contains(mail[0], "https://app.payssage.test") {
		t.Fatalf("mail = %q, want one about the dispute", mail)
	}
	if strings.Contains(mail[0], "ada@") {
		t.Errorf("the mail has the buyer in it: %s", mail[0])
	}

	// Nobody reads another's.
	stranger, read := uuid.NewV7(), "/me/notifications/"+list.Items[0].ID.String()+"/read"
	w.CallAs(stranger.String(), "POST", read, nil).Is(http.StatusNotFound)
	if got := w.Notifications(stranger, ""); len(got.Items) != 0 {
		t.Errorf("a stranger sees %+v", got)
	}
	w.Call("POST", read, nil).Is(http.StatusNoContent)
	if got := w.Notifications(w.Owner, "?unread=true"); len(got.Items) != 0 || got.UnreadCount != 0 {
		t.Errorf("unread = %+v, want none", got)
	}
}

func TestNotifications_WhoHears(t *testing.T) {
	w := api.New(t)
	org := w.NewOrg()
	s := api.Shop{Wallet: w.ID(w.Call("POST", "/wallets", api.Object{"name": "Main", "organization_id": org}))}
	w.NewCollector(s.Wallet, "client-org")
	s.Seller = w.Connect(s.Wallet, 9000000500)
	admin, member := w.Join(org, "admin"), w.Join(org, "member")
	dispute := func(order string) {
		intent := w.Checkout(s, api.NewCard(s.Seller, order, order))
		w.Receive()
		w.Outcome(intent, mercadopago.Disputed)
		w.Receive()
	}
	heard := func(person uuid.UUID, want int) {
		t.Helper()
		got := 0
		for _, mail := range w.Mail.To(person) {
			if strings.Contains(mail, "disputed") {
				got++
			}
		}
		if got != want {
			t.Errorf("%s got %d emails, want %d", person, got, want)
		}
	}
	dispute("1")
	heard(w.Owner, 1)
	heard(admin, 1)
	heard(member, 0)

	w.Call("PATCH", "/wallets/"+s.Wallet+"/settings", api.Object{"notify": "owner"}).Is(http.StatusOK)
	dispute("2")
	heard(w.Owner, 2)
	heard(admin, 1)
}

func TestNotifications_SellerAndWebhooks(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.App.Failing(true)
	w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	w.Receive()
	giveUpDeliveries(w)
	w.MP.Disconnect(9000000002, "client-"+s.Wallet)
	w.Receive()
	giveUpDeliveries(w) // another failure, on the same day

	kinds := map[models.NotificationKind]int{}
	for _, n := range w.Notifications(w.Owner, "").Items {
		kinds[n.Kind]++
	}
	if len(kinds) != 2 || kinds[models.NotificationWebhookFailing] != 1 || kinds[models.NotificationSellerDisconnected] != 1 {
		t.Errorf("notifications = %v, want one of each", kinds)
	}
}

func TestNotifications_ManyRefundsAndPages(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	for i := range 20 {
		intent := w.Checkout(s, api.NewCard(s.Seller, strconv.Itoa(i), strconv.Itoa(i)))
		if i < 5 {
			w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
			w.Receive()
		}
	}
	if got := w.Notifications(w.Owner, ""); len(got.Items) != 0 {
		t.Fatalf("notifications = %+v, want none before there are enough sales", got.Items)
	}
	for i := range 2 {
		w.Call("POST", "/wallets/"+s.Wallet+"/orders/"+strconv.Itoa(10+i)+"/refunds", api.Object{"idempotency_key": "k"}).Is(http.StatusCreated)
		w.Receive()
	}
	if got := w.Notifications(w.Owner, ""); len(got.Items) != 1 || got.Items[0].Kind != models.NotificationHighRefunds || got.Items[0].ReferenceID.String() != s.Seller {
		t.Fatalf("notifications = %+v, want one about the seller", got.Items)
	}

	_, err := w.Pool.Exec(t.Context(), `INSERT INTO notifications (actor_id, kind, reference_id, details) SELECT $1, 'dispute_opened', gen_random_uuid(), '{"name":"x"}' FROM generate_series(1, 4)`, w.Owner)
	if err != nil {
		t.Fatal(err)
	}
	first := w.Notifications(w.Owner, "?limit=3")
	rest := w.Notifications(w.Owner, "?limit=3&cursor="+first.NextCursor.String())
	if len(first.Items) != 3 || len(rest.Items) != 2 || rest.NextCursor != nil {
		t.Errorf("pages of %d and %d, want 3 and 2", len(first.Items), len(rest.Items))
	}
}

// giveUpDeliveries is what the queue does once a delivery ran out of tries.
func giveUpDeliveries(w *api.API) {
	w.T.Helper()
	var pending []uuid.UUID
	err := w.Pool.QueryRow(w.T.Context(), `SELECT array_agg(id) FROM webhook_deliveries WHERE status = 'pending'`).Scan(&pending)
	if err != nil {
		w.T.Fatal(err)
	}
	for _, id := range pending {
		env, err := libjobs.Encode(w.T.Context(), libjobs.New("webhook.deliver", models.WebhookDeliveryJob{DeliveryID: id}))
		if err != nil {
			w.T.Fatal(err)
		}
		w.Jobs.Registry().Handle(w.T.Context(), libjobs.Delivery{Envelope: env, Dead: true})
	}
	w.Jobs.Work(w.T)
}
