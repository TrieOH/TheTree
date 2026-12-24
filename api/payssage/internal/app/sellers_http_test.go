package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"payssage/internal/fakes/mercadopago"
	"payssage/internal/fakes/script"
	"payssage/models"
)

// The app hears about a new seller from Payssage. The browser goes back with
// nothing about them.
func TestSellers_Connecting(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	var consent, back string
	w.call("POST", "/providers/mercadopago/connect", object{
		"flow": "seller", "wallet_id": s.wallet, "final_redirect_url": "https://app.test/done", "reference": "organizer-7",
	}).into(http.StatusOK, &consent)
	_, state, _ := strings.Cut(consent, "state=")
	callback := "/providers/mercadopago/callback?code=" + w.mp.Approve(500) + "&state=" + state
	w.send("GET", callback, nil, http.Header{}).into(http.StatusOK, &back)
	if back != "https://app.test/done" {
		t.Errorf("the browser goes to %s, want only the app's page", back)
	}
	w.jobs.run(t)
	event := w.app.last()
	seller := event["payload"].(object)
	if event["event_type"] != "seller.connected" || seller["reference"] != "organizer-7" || seller["public_key"] != "APP_USR-public-500" || event["intent_id"] != nil {
		t.Errorf("event = %v, want the new seller with its key and our reference", event)
	}
	// The link works once.
	w.send("GET", callback, nil, http.Header{}).problem(http.StatusNotFound, "not-found")
}

func TestSellers_AnOldLinkIsRefused(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	var consent string
	w.call("POST", "/providers/mercadopago/connect", object{"flow": "seller", "wallet_id": s.wallet, "final_redirect_url": "https://app.test/done"}).into(http.StatusOK, &consent)
	_, err := w.pool.Exec(t.Context(), `UPDATE oauth_states SET expires_at = now() - interval '1 second'`)
	if err != nil {
		t.Fatal(err)
	}
	_, state, _ := strings.Cut(consent, "state=")
	w.send("GET", "/providers/mercadopago/callback?code=x&state="+state, nil, http.Header{}).problem(http.StatusNotFound, "not-found")
}

// One connection serves everything the app sells: the same account again is
// the same seller, also after it left.
func TestSellers_SameAccountIsOneSeller(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	account := w.sellers(s.wallet)[0].ProviderUserID
	if again := w.connect(s.wallet, 9000000002); again != s.seller || len(w.sellers(s.wallet)) != 1 {
		t.Errorf("connected %s again and got seller %s, want %s", account, again, s.seller)
	}
	w.checkout(s, newPix(s.seller, "order-1"))
	w.call("POST", "/providers/mercadopago/revoke", object{"flow": "seller", "id": s.seller}).is(http.StatusNoContent)
	if back := w.connect(s.wallet, 9000000002); back != s.seller {
		t.Errorf("came back as %s, want %s", back, s.seller)
	}
	w.checkout(s, newPix(s.seller, "order-2"))
}

func TestSellers_AnotherAccountIsNotTheSameSeller(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	var consent string
	w.call("POST", "/providers/mercadopago/connect", object{
		"flow": "seller", "wallet_id": s.wallet, "seller_id": s.seller, "final_redirect_url": "https://app.test/done",
	}).into(http.StatusOK, &consent)
	_, state, _ := strings.Cut(consent, "state=")
	w.send("GET", "/providers/mercadopago/callback?code="+w.mp.Approve(501)+"&state="+state, nil, http.Header{}).
		problem(http.StatusConflict, "seller-has-another-account")
}

// Disconnecting cancels what's open, then the connection at the provider, and
// takes no new payments.
func TestSellers_Disconnecting(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	open := w.checkout(s, newPix(s.seller, "open"))
	stuck := w.checkout(s, newPix(s.seller, "stuck"))
	_, err := w.pool.Exec(t.Context(), `UPDATE intents SET provider_data = '{"transaction_id":"1"}' WHERE id = $1`, stuck.ID)
	if err != nil {
		t.Fatal(err)
	}
	token := w.sellerToken(s.seller)

	w.call("POST", "/providers/mercadopago/revoke", object{"flow": "seller", "id": s.seller}).is(http.StatusNoContent)
	if got := w.intent(open.ID.String()); got.Status != models.IntentStatusCancelled {
		t.Errorf("open payment = %s, want cancelled", got.Status)
	}
	if got := w.intent(stuck.ID.String()); !got.Unfollowed || got.Status != models.IntentStatusPending {
		t.Errorf("the one that couldn't be cancelled = %s, unfollowed %t", got.Status, got.Unfollowed)
	}
	direct := &world{t: t, handler: w.mp}
	direct.send("GET", "/v1/payments/"+open.TransactionID(), nil, http.Header{"Authorization": {"Bearer " + token}}).is(http.StatusUnauthorized)
	w.call("POST", "/wallets/"+s.wallet+"/intents", newPix(s.seller, "new")).problem(http.StatusConflict, "seller-not-connected")
	w.receive() // the provider's own webhook about it changes nothing
	if got := w.app.eventsAbout(true); !slices.Equal(got, []string{"seller.disconnected"}) {
		t.Errorf("events = %v, want one seller.disconnected", got)
	}
}

// The seller removes the app on MercadoPago's own site.
func TestSellers_LeavingAtTheProvider(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	open := w.checkout(s, newPix(s.seller, "open"))
	w.receive()
	w.mp.Disconnect(9000000002, "client-"+s.wallet)
	w.receive()
	if w.sellers(s.wallet)[0].Connected {
		t.Error("the seller still shows as connected")
	}
	if !w.intent(open.ID.String()).Unfollowed {
		t.Error("the open payment isn't marked as unfollowed")
	}
	if got := w.app.eventsAbout(true); !slices.Equal(got, []string{"seller.disconnected"}) {
		t.Errorf("events = %v, want one seller.disconnected", got)
	}
}

// The provider refuses to disconnect: the seller is out here all the same.
func TestSellers_ProviderDownWhileDisconnecting(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.mp.Fail(mercadopago.OpDisconnect, script.Failure{Status: http.StatusInternalServerError})
	w.call("POST", "/providers/mercadopago/revoke", object{"flow": "seller", "id": s.seller}).is(http.StatusNoContent)
	if w.sellers(s.wallet)[0].Connected {
		t.Error("the seller still shows as connected")
	}
}

// Univents still gets the seller through the browser, and no seller events.
func TestSellers_Univents(t *testing.T) {
	w := newWorld(t)
	s := w.univentsWallet()
	var consent, back string
	w.call("POST", "/providers/mercadopago/connect", object{"flow": "seller", "wallet_id": s.wallet, "final_redirect_url": "https://univents.test/cb"}).into(http.StatusOK, &consent)
	_, state, _ := strings.Cut(consent, "state=")
	w.send("GET", "/providers/mercadopago/callback?code="+w.mp.Approve(9000000077)+"&state="+state, nil, http.Header{}).into(http.StatusOK, &back)
	if back != "https://univents.test/cb?credential_id="+s.seller+"&public_key=APP_USR-public-9000000077" {
		t.Errorf("the browser goes to %s", back)
	}
	w.jobs.run(t)
	if got := w.app.eventsAbout(true); len(got) != 0 {
		t.Errorf("events = %v, want none about sellers", got)
	}
}
