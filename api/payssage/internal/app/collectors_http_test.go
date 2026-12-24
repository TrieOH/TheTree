package app

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"payssage/internal/fakes/mercadopago"
	"payssage/models"
)

func TestCollector_CredentialsAreCheckedAndHidden(t *testing.T) {
	w := newWorld(t)
	wallet := w.id(w.call("POST", "/wallets", object{"name": "w"}), http.StatusCreated)
	bad := object{"provider": "mercadopago", "name": "x", "client_id": "nobody", "client_secret": "wrong", "webhook_secret": "x"}
	w.call("POST", "/wallets/"+wallet+"/collectors", bad).problem(http.StatusBadRequest, "collector-credentials")

	c := w.newCollector(wallet, "mine")
	if !c.Enabled || c.RedirectURL == "" || !strings.HasSuffix(c.WebhookURL, "/webhooks/collectors/"+c.ID.String()) {
		t.Errorf("collector = %+v, want it on, with the addresses to copy", c)
	}
	list := w.call("GET", "/wallets/"+wallet+"/collectors", nil)
	var stored string
	err := w.pool.QueryRow(t.Context(), `SELECT secrets::text FROM collectors`).Scan(&stored)
	if err != nil {
		t.Fatal(err)
	}
	for where, text := range map[string]string{"the list": string(list.Body), "the database": stored} {
		if strings.Contains(text, "secret-of-mine") || strings.Contains(text, "hook-of-mine") {
			t.Errorf("%s shows the secrets: %s", where, text)
		}
	}
	stranger := uuid.NewV7().String()
	w.callAs(stranger, "GET", "/wallets/"+wallet+"/collectors", nil).is(http.StatusForbidden)
	w.callAs(stranger, "POST", "/collectors/"+c.ID.String()+"/enable", nil).is(http.StatusNotFound)
	w.callAs(stranger, "PATCH", "/collectors/"+c.ID.String(), object{"name": "x"}).is(http.StatusNotFound)
}

// Each client's webhooks are checked with their own secret.
func TestCollector_WebhooksOfOneAreNotAnothers(t *testing.T) {
	w := newWorld(t)
	a, b := w.newShop(), w.newShop()
	w.checkout(a, newCard(a.seller, "order-1", "card-1"))
	hook := w.hooks[0]
	var other struct{ Items []models.Collector }
	w.call("GET", "/wallets/"+b.wallet+"/collectors", nil).into(http.StatusOK, &other)
	_, query, _ := strings.Cut(hook.URL, "?")
	w.send("POST", "/webhooks/collectors/"+other.Items[0].ID.String()+"?"+query, hook.Body, hook.Header).problem(http.StatusUnauthorized, "webhook-signature-mismatch")
	w.receive()
	wantEvents(t, w, "payment.succeeded")
}

// Changing the app: sellers connect again, new payments use the new one, and
// the old payments stay with the one they started with.
func TestCollector_Changing(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	paid := w.checkout(s, newCard(s.seller, "paid", "card-1"))
	open := w.checkout(s, newPix(s.seller, "open"))
	second := w.newCollector(s.wallet, "second")
	if second.Enabled {
		t.Fatal("adding a collector turned it on")
	}

	path := "/collectors/" + second.ID.String() + "/enable"
	var preview models.CollectorSwitch
	w.call("GET", path, nil).into(http.StatusOK, &preview)
	if preview.OpenPayments != 1 || len(preview.SellersToReconnect) != 1 || preview.SellersToReconnect[0].String() != s.seller {
		t.Errorf("preview = %+v, want 1 open payment and the seller to reconnect", preview)
	}
	w.call("POST", path, nil).is(http.StatusOK)

	w.call("POST", "/wallets/"+s.wallet+"/intents", newPix(s.seller, "new")).problem(http.StatusConflict, "seller-not-connected")
	w.connectAs(s, s.seller, 9000000002)
	fresh := w.checkout(s, newPix(s.seller, "new"))
	if *fresh.CollectorID != second.ID || *paid.CollectorID == second.ID {
		t.Errorf("new payment went through %v and the old one through %v", fresh.CollectorID, paid.CollectorID)
	}

	w.refund(paid, object{"idempotency_key": "1"}).is(http.StatusCreated)
	w.call("POST", "/intents/"+open.ID.String()+"/cancel", nil).is(http.StatusOK)
	w.outcome(fresh, mercadopago.Approved)
	w.receive()
	if got := w.intent(fresh.ID.String()).Status; got != models.IntentStatusSucceeded {
		t.Errorf("payment on the new app = %s, want succeeded", got)
	}
}

func TestCollector_SecretsAreReplacedWithoutDisconnecting(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, newPix(s.seller, "order-1"))
	path := "/collectors/" + intent.CollectorID.String()
	w.call("PATCH", path, object{"client_secret": "wrong"}).problem(http.StatusBadRequest, "collector-credentials")

	w.mp.AddApp(mercadopago.App{
		ClientID: "client-" + s.wallet, ClientSecret: "new-secret", WebhookSecret: "new-hook", WebhookURL: "/webhooks" + path,
	})
	w.call("PATCH", path, object{"client_secret": "new-secret", "webhook_secret": "new-hook"}).is(http.StatusOK)
	w.outcome(intent, mercadopago.Approved)
	w.mu.Lock()
	w.hooks = w.hooks[1:] // signed with the old secret
	w.mu.Unlock()
	w.receive()
	wantEvents(t, w, "payment.succeeded")
}

// Without its own app a wallet sells through ours, and has no fee, because the
// provider would pay it to us.
func TestCollector_WalletWithoutOne(t *testing.T) {
	w := newWorld(t)
	w.univentsWallet()
	wallet := w.id(w.call("POST", "/wallets", object{"name": "w"}), http.StatusCreated)
	w.call("PATCH", "/wallets/"+wallet+"/fee", object{"fee_bps": 100}).problem(http.StatusConflict, "fee-needs-collector")
	s := shop{wallet: wallet, seller: w.connect(wallet, 9000000055)}
	if got := w.checkout(s, newCard(s.seller, "order-1", "card-1")); got.Status != models.IntentStatusSucceeded || got.FeeCents != 0 {
		t.Errorf("payment = %s with a fee of %d, want succeeded without one", got.Status, got.FeeCents)
	}
	_, err := w.pool.Exec(t.Context(), `UPDATE wallets SET fee_bps = 100 WHERE id = $1`, wallet)
	if err != nil {
		t.Fatal(err)
	}
	w.call("POST", "/wallets/"+wallet+"/intents", newPix(s.seller, "order-2")).problem(http.StatusConflict, "fee-needs-collector")
}

// The app from the settings becomes our wallet's collector by itself. Sellers
// from before stay connected, and so do their payments.
func TestCollector_MovingOver(t *testing.T) {
	w := newWorld(t)
	s := w.univentsWallet()
	old := w.checkout(s, univentsPix(s.seller, "old"))
	for _, statement := range []string{
		`UPDATE seller_connections SET collector_id = NULL`, `UPDATE intents SET collector_id = NULL`,
		`DELETE FROM oauth_states`, `DELETE FROM collectors`,
	} {
		_, err := w.pool.Exec(t.Context(), statement)
		if err != nil {
			t.Fatal(err)
		}
	}
	w.outcome(old, mercadopago.Approved)
	w.receive() // at the old address, /webhooks/mercadopago
	wantEvents(t, w, "payment.succeeded")
	if got := w.checkout(s, univentsCard(s.seller, "new", "card-1")); got.CollectorID == nil || got.FeeCents != 250 {
		t.Errorf("payment = %+v, want it through our collector, with the fee", got)
	}
	var list struct{ Items []models.Collector }
	w.call("GET", "/wallets/"+s.wallet+"/collectors", nil).into(http.StatusOK, &list)
	if len(list.Items) != 1 || !list.Items[0].Enabled || list.Items[0].ClientID != "app" {
		t.Errorf("collectors = %+v, want ours, on", list.Items)
	}
}
