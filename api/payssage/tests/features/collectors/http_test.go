package collectors_test

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestCollector_CredentialsAreCheckedAndHidden(t *testing.T) {
	w := api.New(t)
	wallet := w.ID(w.Call("POST", "/wallets", api.Object{"name": "w"}))
	bad := api.Object{"provider": "mercadopago", "name": "x", "client_id": "nobody", "client_secret": "wrong", "webhook_secret": "x"}
	w.Call("POST", "/wallets/"+wallet+"/collectors", bad).Problem(http.StatusBadRequest, "collector-credentials")

	c := w.NewCollector(wallet, "mine")
	if !c.Enabled || c.RedirectURL == "" || !strings.HasSuffix(c.WebhookURL, "/webhooks/collectors/"+c.ID.String()) {
		t.Errorf("collector = %+v, want it on, with the addresses to copy", c)
	}
	list := w.Call("GET", "/wallets/"+wallet+"/collectors", nil)
	var stored string
	err := w.Pool.QueryRow(t.Context(), `SELECT secrets::text FROM collectors`).Scan(&stored)
	if err != nil {
		t.Fatal(err)
	}
	for where, text := range map[string]string{"the list": string(list.Body), "the database": stored} {
		if strings.Contains(text, "secret-of-mine") || strings.Contains(text, "hook-of-mine") {
			t.Errorf("%s shows the secrets: %s", where, text)
		}
	}
	stranger := uuid.NewV7().String()
	w.CallAs(stranger, "GET", "/wallets/"+wallet+"/collectors", nil).Is(http.StatusForbidden)
	w.CallAs(stranger, "POST", "/collectors/"+c.ID.String()+"/enable", nil).Is(http.StatusNotFound)
	w.CallAs(stranger, "PATCH", "/collectors/"+c.ID.String(), api.Object{"name": "x"}).Is(http.StatusNotFound)
}

// Each client's webhooks are checked with their own secret.
func TestCollector_WebhooksOfOneAreNotAnothers(t *testing.T) {
	w := api.New(t)
	a, b := w.NewShop(), w.NewShop()
	w.Checkout(a, api.NewCard(a.Seller, "order-1", "card-1"))
	hook := w.Hooks[0]
	var other struct{ Items []models.Collector }
	w.Call("GET", "/wallets/"+b.Wallet+"/collectors", nil).Into(http.StatusOK, &other)
	_, query, _ := strings.Cut(hook.URL, "?")
	w.Send("POST", "/webhooks/collectors/"+other.Items[0].ID.String()+"?"+query, hook.Body, hook.Header).Problem(http.StatusUnauthorized, "webhook-signature-mismatch")
	w.Receive()
	api.WantEvents(t, w, "payment.succeeded")
}

// Changing the app: sellers connect again, new payments use the new one, and
// the old payments stay with the one they started with.
func TestCollector_Changing(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	paid := w.Checkout(s, api.NewCard(s.Seller, "paid", "card-1"))
	open := w.Checkout(s, api.NewPix(s.Seller, "open"))
	second := w.NewCollector(s.Wallet, "second")
	if second.Enabled {
		t.Fatal("adding a collector turned it on")
	}

	path := "/collectors/" + second.ID.String() + "/enable"
	var preview models.CollectorSwitch
	w.Call("GET", path, nil).Into(http.StatusOK, &preview)
	if preview.OpenPayments != 1 || len(preview.SellersToReconnect) != 1 || preview.SellersToReconnect[0].String() != s.Seller {
		t.Errorf("preview = %+v, want 1 open payment and the seller to reconnect", preview)
	}
	w.Call("POST", path, nil).Is(http.StatusOK)

	w.Call("POST", "/wallets/"+s.Wallet+"/intents", api.NewPix(s.Seller, "new")).Problem(http.StatusConflict, "seller-not-connected")
	w.ConnectAs(s, s.Seller, 9000000002)
	fresh := w.Checkout(s, api.NewPix(s.Seller, "new"))
	if *fresh.CollectorID != second.ID || *paid.CollectorID == second.ID {
		t.Errorf("new payment went through %v and the old one through %v", fresh.CollectorID, paid.CollectorID)
	}

	w.Refund(paid, api.Object{"idempotency_key": "1"}).Is(http.StatusCreated)
	w.Call("POST", "/intents/"+open.ID.String()+"/cancel", nil).Is(http.StatusOK)
	w.Outcome(fresh, mercadopago.Approved)
	w.Receive()
	if got := w.Intent(fresh.ID.String()).Status; got != models.IntentStatusSucceeded {
		t.Errorf("payment on the new app = %s, want succeeded", got)
	}
}

func TestCollector_SecretsAreReplacedWithoutDisconnecting(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	path := "/collectors/" + intent.CollectorID.String()
	w.Call("PATCH", path, api.Object{"client_secret": "wrong"}).Problem(http.StatusBadRequest, "collector-credentials")

	w.MP.AddApp(mercadopago.App{
		ClientID: "client-" + s.Wallet, ClientSecret: "new-secret", WebhookSecret: "new-hook", WebhookURL: "/webhooks" + path,
	})
	w.Call("PATCH", path, api.Object{"client_secret": "new-secret", "webhook_secret": "new-hook"}).Is(http.StatusOK)
	for _, c := range []struct {
		sent api.Object
		want string
	}{{api.Object{"public_key": "pk"}, "pk"}, {api.Object{"name": "Renamed"}, "pk"}, {api.Object{"public_key": nil}, ""}} {
		var got models.Collector
		w.Call("PATCH", path, c.sent).Into(http.StatusOK, &got)
		if got.PublicKey != c.want {
			t.Errorf("%v left the public key %q, want %q", c.sent, got.PublicKey, c.want)
		}
	}
	w.Outcome(intent, mercadopago.Approved)
	w.Mu.Lock()
	w.Hooks = w.Hooks[1:] // signed with the old secret
	w.Mu.Unlock()
	w.Receive()
	api.WantEvents(t, w, "payment.succeeded")
}

// Without its own app a wallet sells through ours, and has no fee, because the
// provider would pay it to us.
func TestCollector_WalletWithoutOne(t *testing.T) {
	w := api.New(t)
	wallet := w.ID(w.Call("POST", "/wallets", api.Object{"name": "w"}))
	w.Call("PATCH", "/wallets/"+wallet+"/fee", api.Object{"fee_bps": 100}).Problem(http.StatusConflict, "fee-needs-collector")
	s := api.Shop{Wallet: wallet, Seller: w.Connect(wallet, 9000000055)}
	if got := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1")); got.Status != models.IntentStatusSucceeded || got.FeeCents != 0 {
		t.Errorf("payment = %s with a fee of %d, want succeeded without one", got.Status, got.FeeCents)
	}
	_, err := w.Pool.Exec(t.Context(), `UPDATE wallets SET fee_bps = 100 WHERE id = $1`, wallet)
	if err != nil {
		t.Fatal(err)
	}
	w.Call("POST", "/wallets/"+wallet+"/intents", api.NewPix(s.Seller, "order-2")).Problem(http.StatusConflict, "fee-needs-collector")
}

// A wallet that sold through Payssage's app gets its own: what came before
// finishes, and is refunded, through the first one.
func TestCollector_FromThePlatformsApp(t *testing.T) {
	w := api.New(t)
	s := api.Shop{Wallet: w.ID(w.Call("POST", "/wallets", api.Object{"name": "w"}))}
	s.Seller = w.Connect(s.Wallet, 9000000055)
	w.Listen(s.Wallet)
	old := w.Checkout(s, api.NewPix(s.Seller, "old"))
	w.NewCollector(s.Wallet, "client-own")
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", api.NewCard(s.Seller, "new", "card-1")).Problem(http.StatusConflict, "seller-not-connected")

	w.Receive()
	w.Outcome(old, mercadopago.Approved)
	w.Receive()
	w.Call("POST", "/intents/"+old.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
}
