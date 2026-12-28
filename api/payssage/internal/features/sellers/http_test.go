package sellers_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/providers/fakes/script"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

// The app hears about a new seller from Payssage. The browser goes back with
// nothing about them.
func TestSellers_Connecting(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	var consent, back string
	w.Call("POST", "/providers/mercadopago/connect", api.Object{
		"flow": "seller", "wallet_id": s.Wallet, "final_redirect_url": "https://app.test/done", "reference": "organizer-7",
	}).Into(http.StatusOK, &consent)
	_, state, _ := strings.Cut(consent, "state=")
	callback := "/providers/mercadopago/callback?code=" + w.MP.Approve(500) + "&state=" + state
	w.Send("GET", callback, nil, http.Header{}).Into(http.StatusOK, &back)
	if back != "https://app.test/done" {
		t.Errorf("the browser goes to %s, want only the app's page", back)
	}
	w.Jobs.Work(t)
	event := w.App.Last()
	seller := event["payload"].(api.Object)
	if event["event_type"] != "seller.connected" || seller["reference"] != "organizer-7" || seller["public_key"] != "APP_USR-public-500" || event["intent_id"] != nil {
		t.Errorf("event = %v, want the new seller with its key and our reference", event)
	}
	// The link works once.
	w.Send("GET", callback, nil, http.Header{}).Problem(http.StatusNotFound, "not-found")
}

func TestSellers_AnOldLinkIsRefused(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	var consent string
	w.Call("POST", "/providers/mercadopago/connect", api.Object{"flow": "seller", "wallet_id": s.Wallet, "final_redirect_url": "https://app.test/done"}).Into(http.StatusOK, &consent)
	_, err := w.Pool.Exec(t.Context(), `UPDATE oauth_states SET expires_at = now() - interval '1 second'`)
	if err != nil {
		t.Fatal(err)
	}
	_, state, _ := strings.Cut(consent, "state=")
	w.Send("GET", "/providers/mercadopago/callback?code=x&state="+state, nil, http.Header{}).Problem(http.StatusNotFound, "not-found")
}

// One connection serves everything the app sells: the same account again is
// the same seller, also after it left.
func TestSellers_SameAccountIsOneSeller(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	account := w.Sellers(s.Wallet)[0].ProviderUserID
	if again := w.Connect(s.Wallet, 9000000002); again != s.Seller || len(w.Sellers(s.Wallet)) != 1 {
		t.Errorf("connected %s again and got seller %s, want %s", account, again, s.Seller)
	}
	w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	w.Call("POST", "/providers/mercadopago/revoke", api.Object{"flow": "seller", "id": s.Seller}).Is(http.StatusNoContent)
	if back := w.Connect(s.Wallet, 9000000002); back != s.Seller {
		t.Errorf("came back as %s, want %s", back, s.Seller)
	}
	w.Checkout(s, api.NewPix(s.Seller, "order-2"))
}

func TestSellers_AnotherAccountIsNotTheSameSeller(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	var consent string
	w.Call("POST", "/providers/mercadopago/connect", api.Object{
		"flow": "seller", "wallet_id": s.Wallet, "seller_id": s.Seller, "final_redirect_url": "https://app.test/done",
	}).Into(http.StatusOK, &consent)
	_, state, _ := strings.Cut(consent, "state=")
	w.Send("GET", "/providers/mercadopago/callback?code="+w.MP.Approve(501)+"&state="+state, nil, http.Header{}).
		Problem(http.StatusConflict, "seller-has-another-account")
}

// Disconnecting cancels what's open, then the connection at the provider, and
// takes no new payments.
func TestSellers_Disconnecting(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	open := w.Checkout(s, api.NewPix(s.Seller, "open"))
	stuck := w.Checkout(s, api.NewPix(s.Seller, "stuck"))
	_, err := w.Pool.Exec(t.Context(), `UPDATE intents SET provider_data = '{"transaction_id":"1"}' WHERE id = $1`, stuck.ID)
	if err != nil {
		t.Fatal(err)
	}
	token := w.SellerToken(s.Seller)

	w.Call("POST", "/providers/mercadopago/revoke", api.Object{"flow": "seller", "id": s.Seller}).Is(http.StatusNoContent)
	if got := w.Intent(open.ID.String()); got.Status != models.IntentStatusCancelled {
		t.Errorf("open payment = %s, want cancelled", got.Status)
	}
	if got := w.Intent(stuck.ID.String()); !got.Unfollowed || got.Status != models.IntentStatusPending {
		t.Errorf("the one that couldn't be cancelled = %s, unfollowed %t", got.Status, got.Unfollowed)
	}
	direct := &api.API{T: t, Handler: w.MP}
	direct.Send("GET", "/v1/payments/"+open.TransactionID(), nil, http.Header{"Authorization": {"Bearer " + token}}).Is(http.StatusUnauthorized)
	w.Call("POST", "/wallets/"+s.Wallet+"/intents", api.NewPix(s.Seller, "new")).Problem(http.StatusConflict, "seller-not-connected")
	w.Receive() // the provider's own webhook about it changes nothing
	if got := w.App.EventsAbout(true); !slices.Equal(got, []string{"seller.disconnected"}) {
		t.Errorf("events = %v, want one seller.disconnected", got)
	}
}

// The seller removes the app on MercadoPago's own site.
func TestSellers_LeavingAtTheProvider(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	open := w.Checkout(s, api.NewPix(s.Seller, "open"))
	w.Receive()
	w.MP.Disconnect(9000000002, "client-"+s.Wallet)
	w.Receive()
	if w.Sellers(s.Wallet)[0].Connected {
		t.Error("the seller still shows as connected")
	}
	if !w.Intent(open.ID.String()).Unfollowed {
		t.Error("the open payment isn't marked as unfollowed")
	}
	if got := w.App.EventsAbout(true); !slices.Equal(got, []string{"seller.disconnected"}) {
		t.Errorf("events = %v, want one seller.disconnected", got)
	}
}

// The provider refuses to disconnect: the seller is out here all the same.
func TestSellers_ProviderDownWhileDisconnecting(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.MP.Fail(mercadopago.OpDisconnect, script.Failure{Status: http.StatusInternalServerError})
	w.Call("POST", "/providers/mercadopago/revoke", api.Object{"flow": "seller", "id": s.Seller}).Is(http.StatusNoContent)
	if w.Sellers(s.Wallet)[0].Connected {
		t.Error("the seller still shows as connected")
	}
}

func canSell(w *api.API, s api.Shop, order string) bool {
	w.T.Helper()
	return w.Call("POST", "/wallets/"+s.Wallet+"/intents", api.NewCard(s.Seller, order, order)).Status == http.StatusCreated
}

// Disconnecting at MercadoPago ends every connection of the account to the
// app. So it's only asked for when the last one goes.
func TestSellers_SameAccountInTwoWallets(t *testing.T) {
	const account = 9000000700
	for name, setUp := range map[string]struct {
		clientID string
		ready    func(w *api.API, wallet string)
	}{
		"both through Payssage's app":      {"app", func(*api.API, string) {}},
		"two collectors with the same app": {"client-same", func(w *api.API, wallet string) { w.NewCollector(wallet, "client-same") }},
	} {
		t.Run(name, func(t *testing.T) {
			w := api.New(t)
			shops := make([]api.Shop, 0, 2)
			for _, wallet := range []string{"one", "two"} {
				s := api.Shop{Wallet: w.ID(w.Call("POST", "/wallets", api.Object{"name": wallet}))}
				setUp.ready(w, s.Wallet)
				s.Seller = w.Connect(s.Wallet, account)
				shops = append(shops, s)
			}
			leave := func(s api.Shop) {
				w.Call("POST", "/providers/mercadopago/revoke", api.Object{"flow": "seller", "id": s.Seller}).Is(http.StatusNoContent)
				w.Receive()
			}
			leave(shops[0])
			if n := w.Disconnects(account, setUp.clientID); n != 0 {
				t.Fatalf("asked MercadoPago to disconnect %d times while the other wallet uses it", n)
			}
			if canSell(w, shops[0], "1") || !canSell(w, shops[1], "2") {
				t.Error("want the first wallet's seller out, and the second's still selling")
			}
			leave(shops[1])
			if n := w.Disconnects(account, setUp.clientID); n != 1 {
				t.Errorf("asked MercadoPago to disconnect %d times, want once, by the last", n)
			}
		})
	}
}

// The seller removes the app on MercadoPago's site: every wallet that uses it
// loses them, though MercadoPago only tells one address.
func TestSellers_LeavingAtTheProviderEverywhere(t *testing.T) {
	w := api.New(t)
	shops := make([]api.Shop, 0, 2)
	for _, wallet := range []string{"one", "two"} {
		s := api.Shop{Wallet: w.ID(w.Call("POST", "/wallets", api.Object{"name": wallet}))}
		w.NewCollector(s.Wallet, "client-same")
		s.Seller = w.Connect(s.Wallet, 9000000700)
		shops = append(shops, s)
	}
	w.MP.Disconnect(9000000700, "client-same")
	w.Receive()
	for _, s := range shops {
		if w.Sellers(s.Wallet)[0].Connected {
			t.Errorf("the seller of wallet %s still shows as connected", s.Wallet)
		}
	}
}
