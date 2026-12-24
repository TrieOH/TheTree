package app

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"payssage/models"
)

func (w *world) newKey(wallet string) models.CreatedWalletKey {
	w.t.Helper()
	var key models.CreatedWalletKey
	w.call("POST", "/wallets/"+wallet+"/keys", object{"name": "app", "can_refund": false}).into(http.StatusCreated, &key)
	return key
}

func (w *world) callKey(key, method, path string, body any) answer {
	w.t.Helper()
	return w.send(method, path, body, http.Header{"X-Api-Key": {key}})
}

func TestWalletKey_WhatItCanDo(t *testing.T) {
	w := newWorld(t)
	s, other := w.newShop(), w.newShop()
	key := w.newKey(s.wallet).Key

	var intent models.Intent
	w.callKey(key, "POST", "/wallets/"+s.wallet+"/intents", univentsPix(s.seller, "order-1")).into(http.StatusCreated, &intent)
	w.callKey(key, "GET", "/intents/"+intent.ID.String(), nil).is(http.StatusOK)
	w.callKey(key, "GET", "/wallets/"+s.wallet+"/orders/order-1", nil).is(http.StatusOK)
	w.callKey(key, "GET", "/wallets/"+s.wallet+"/sellers", nil).is(http.StatusOK)
	w.callKey(key, "POST", "/providers/mercadopago/connect", object{"flow": "seller", "wallet_id": s.wallet, "final_redirect_url": "https://app.test/done"}).is(http.StatusOK)
	w.callKey(key, "POST", "/intents/"+intent.ID.String()+"/cancel", nil).is(http.StatusOK)

	// Everything else, and every other wallet, even of the same person.
	theirs := w.checkout(other, univentsPix(other.seller, "order-1"))
	for path, body := range map[string]object{
		"PATCH /wallets/" + s.wallet + "/fee":                      {"fee_bps": 1},
		"PATCH /wallets/" + s.wallet + "/sandbox":                  {"sandbox": true},
		"POST /wallets/" + s.wallet + "/webhooks/endpoints":        {"name": "x", "url": "https://x.test"},
		"GET /wallets/" + other.wallet + "/sellers":                nil,
		"GET /wallets/" + other.wallet + "/orders/order-1":         nil,
		"GET /intents/" + theirs.ID.String():                       nil,
		"POST /intents/" + theirs.ID.String() + "/cancel":          nil,
		"POST /wallets/" + other.wallet + "/intents":               univentsPix(other.seller, "order-2"),
		"POST /wallets/" + s.wallet + "/orders/order-1/refunds":    {"idempotency_key": "1"},
		"POST /testmode/intents/" + theirs.ID.String() + "/refund": nil,
	} {
		method, url, _ := strings.Cut(path, " ")
		if got := w.callKey(key, method, url, body); got.Status != http.StatusForbidden {
			t.Errorf("%s = %d, want 403: %s", path, got.Status, got.Body)
		}
	}
	// These don't take a key at all, or need a person.
	w.callKey(key, "GET", "/wallets/"+s.wallet+"/keys", nil).is(http.StatusUnauthorized)
	w.callKey(key, "POST", "/wallets", object{"name": "mine"}).is(http.StatusForbidden)
	w.callKey(key, "POST", "/providers/mercadopago/connect", object{"flow": "collector", "final_redirect_url": "https://app.test"}).is(http.StatusBadRequest)
}

func TestWalletKey_RefundsAreSwitchedOn(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	intent := w.checkout(s, univentsCard(s.seller, "order-1", "card-1"))
	key := w.newKey(s.wallet)
	refund := "/intents/" + intent.ID.String() + "/refund"
	w.callKey(key.Key, "POST", refund, nil).problem(http.StatusForbidden, "insufficient-role")
	w.call("PATCH", "/wallets/"+s.wallet+"/keys/"+key.ID.String(), object{"can_refund": true}).is(http.StatusOK)
	w.callKey(key.Key, "POST", refund, nil).is(http.StatusOK)
}

// Two keys work at once, so one can be swapped without stopping the app.
func TestWalletKey_RevokedAndListed(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	old, fresh := w.newKey(s.wallet), w.newKey(s.wallet)
	sellers := "/wallets/" + s.wallet + "/sellers"
	w.callKey(old.Key, "GET", sellers, nil).is(http.StatusOK)
	w.callKey(fresh.Key, "GET", sellers, nil).is(http.StatusOK)

	w.call("DELETE", "/wallets/"+s.wallet+"/keys/"+old.ID.String(), nil).is(http.StatusNoContent)
	w.callKey(old.Key, "GET", sellers, nil).problem(http.StatusUnauthorized, "invalid-api-key")
	w.callKey(fresh.Key, "GET", sellers, nil).is(http.StatusOK)
	w.callKey(fresh.Key[:len(fresh.Key)-1]+"x", "GET", sellers, nil).problem(http.StatusUnauthorized, "invalid-api-key")

	list := w.call("GET", "/wallets/"+s.wallet+"/keys", nil)
	if strings.Contains(string(list.Body), fresh.Key) {
		t.Error("the list shows the key")
	}
	var keys struct{ Items []models.WalletKey }
	list.into(http.StatusOK, &keys)
	if len(keys.Items) != 2 || keys.Items[0].RevokedAt == nil || keys.Items[1].LastUsedAt == nil {
		t.Errorf("keys = %+v, want the first revoked and the second used", keys.Items)
	}
	stranger := uuid.NewV7().String()
	w.callAs(stranger, "GET", "/wallets/"+s.wallet+"/keys", nil).is(http.StatusForbidden)
	w.callAs(stranger, "POST", "/wallets/"+s.wallet+"/keys", object{"name": "mine"}).is(http.StatusForbidden)
}

func TestWalletKey_Limit(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	busy, calm := w.newKey(s.wallet).Key, w.newKey(s.wallet).Key
	path := "/wallets/" + s.wallet + "/sellers"
	var limited answer
	for range 1000 {
		limited = w.callKey(busy, "GET", path, nil)
		if limited.Status == http.StatusTooManyRequests {
			break
		}
	}
	limited.problem(http.StatusTooManyRequests, "rate-limited")
	if limited.Header.Get("Retry-After") == "" {
		t.Error("the answer doesn't say when to try again")
	}
	w.callKey(calm, "GET", path, nil).is(http.StatusOK)
}

// Univents keeps working with its IdentityX key, and nobody else does.
func TestIdentityXKeys_OnlyUnivents(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	univents := w.owner.String() // the harness signs in whoever the key names
	var intent models.Intent
	w.callKey(univents, "GET", "/wallets/"+s.wallet, nil).is(http.StatusOK)
	w.callKey(univents, "POST", "/wallets/"+s.wallet+"/intents", univentsCard(s.seller, "order-1", "card-1")).into(http.StatusCreated, &intent)
	w.callKey(univents, "POST", "/intents/"+intent.ID.String()+"/refund", nil).is(http.StatusOK)
	w.callKey(univents, "GET", "/wallets/"+s.wallet+"/sellers", nil).is(http.StatusOK)

	w.callKey(uuid.NewV7().String(), "GET", "/wallets/"+s.wallet, nil).problem(http.StatusUnauthorized, "invalid-api-key")
}
