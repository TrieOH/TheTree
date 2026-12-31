package wallet_keys_test

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestWalletKey_WhatItCanDo(t *testing.T) {
	w := api.New(t)
	s, other := w.NewShop(), w.NewShop()
	key := w.NewKey(s.Wallet).Key

	var intent models.Intent
	w.CallKey(key, "POST", "/wallets/"+s.Wallet+"/intents", api.NewPix(s.Seller, "order-1")).Into(http.StatusCreated, &intent)
	w.CallKey(key, "GET", "/intents/"+intent.ID.String(), nil).Is(http.StatusOK)
	w.CallKey(key, "GET", "/wallets/"+s.Wallet+"/orders/order-1", nil).Is(http.StatusOK)
	w.CallKey(key, "GET", "/wallets/"+s.Wallet+"/sellers", nil).Is(http.StatusOK)
	w.CallKey(key, "POST", "/providers/mercadopago/connect", api.Object{"flow": "seller", "wallet_id": s.Wallet, "final_redirect_url": "https://app.test/done"}).Is(http.StatusOK)
	w.CallKey(key, "POST", "/intents/"+intent.ID.String()+"/cancel", nil).Is(http.StatusOK)

	// Everything else, and every other wallet, even of the same person.
	theirs := w.Checkout(other, api.NewPix(other.Seller, "order-1"))
	for path, body := range map[string]api.Object{
		"POST /wallets/" + s.Wallet + "/webhooks/endpoints":        {"name": "x", "url": "https://x.test"},
		"GET /wallets/" + other.Wallet + "/sellers":                nil,
		"GET /wallets/" + other.Wallet + "/orders/order-1":         nil,
		"GET /intents/" + theirs.ID.String():                       nil,
		"POST /intents/" + theirs.ID.String() + "/cancel":          nil,
		"POST /wallets/" + other.Wallet + "/intents":               api.NewPix(other.Seller, "order-2"),
		"POST /wallets/" + s.Wallet + "/orders/order-1/refunds":    {"idempotency_key": "1"},
		"POST /testmode/intents/" + theirs.ID.String() + "/refund": nil,
	} {
		method, url, _ := strings.Cut(path, " ")
		if got := w.CallKey(key, method, url, body); got.Status != http.StatusForbidden {
			t.Errorf("%s = %d, want 403: %s", path, got.Status, got.Body)
		}
	}
	// These don't take a key at all, or need a person.
	w.CallKey(key, "GET", "/wallets/"+s.Wallet+"/keys", nil).Is(http.StatusUnauthorized)
	w.CallKey(key, "POST", "/wallets", api.Object{"name": "mine"}).Is(http.StatusUnauthorized)
	w.CallKey(key, "PATCH", "/wallets/"+s.Wallet+"/fee", api.Object{"fee_bps": 1}).Is(http.StatusUnauthorized)
	w.CallKey(key, "PATCH", "/wallets/"+s.Wallet+"/sandbox", api.Object{"sandbox": true}).Is(http.StatusUnauthorized)
	w.CallKey(key, "POST", "/providers/mercadopago/connect", api.Object{"flow": "collector", "final_redirect_url": "https://app.test"}).Is(http.StatusBadRequest)
}

func TestWalletKey_RefundsAreSwitchedOn(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	key := w.NewKey(s.Wallet)
	refund := "/intents/" + intent.ID.String() + "/refunds"
	w.CallKey(key.Key, "POST", refund, api.Object{"idempotency_key": "all"}).Problem(http.StatusForbidden, "insufficient-role")
	w.Call("PATCH", "/wallets/"+s.Wallet+"/keys/"+key.ID.String(), api.Object{"can_refund": true}).Is(http.StatusOK)
	w.CallKey(key.Key, "POST", refund, api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
}

// Two keys work at once, so one can be swapped without stopping the app.
func TestWalletKey_RevokedAndListed(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	old, fresh := w.NewKey(s.Wallet), w.NewKey(s.Wallet)
	sellers := "/wallets/" + s.Wallet + "/sellers"
	w.CallKey(old.Key, "GET", sellers, nil).Is(http.StatusOK)
	w.CallKey(fresh.Key, "GET", sellers, nil).Is(http.StatusOK)

	w.Call("DELETE", "/wallets/"+s.Wallet+"/keys/"+old.ID.String(), nil).Is(http.StatusNoContent)
	w.CallKey(old.Key, "GET", sellers, nil).Problem(http.StatusUnauthorized, "invalid-api-key")
	w.CallKey(fresh.Key, "GET", sellers, nil).Is(http.StatusOK)
	w.CallKey(fresh.Key+"x", "GET", sellers, nil).Problem(http.StatusUnauthorized, "invalid-api-key")

	list := w.Call("GET", "/wallets/"+s.Wallet+"/keys", nil)
	if strings.Contains(string(list.Body), fresh.Key) {
		t.Error("the list shows the key")
	}
	var keys struct{ Items []models.WalletKey }
	list.Into(http.StatusOK, &keys)
	if len(keys.Items) != 2 || keys.Items[0].RevokedAt == nil || keys.Items[1].LastUsedAt == nil {
		t.Errorf("keys = %+v, want the first revoked and the second used", keys.Items)
	}
	stranger := uuid.NewV7().String()
	w.CallAs(stranger, "GET", "/wallets/"+s.Wallet+"/keys", nil).Is(http.StatusForbidden)
	w.CallAs(stranger, "POST", "/wallets/"+s.Wallet+"/keys", api.Object{"name": "mine"}).Is(http.StatusForbidden)
}

func TestWalletKey_Limit(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	busy, calm := w.NewKey(s.Wallet).Key, w.NewKey(s.Wallet).Key
	path := "/wallets/" + s.Wallet + "/sellers"
	var limited api.Answer
	for range 1000 {
		limited = w.CallKey(busy, "GET", path, nil)
		if limited.Status == http.StatusTooManyRequests {
			break
		}
	}
	limited.Problem(http.StatusTooManyRequests, "rate-limited")
	if limited.Header.Get("Retry-After") == "" {
		t.Error("the answer doesn't say when to try again")
	}
	w.CallKey(calm, "GET", path, nil).Is(http.StatusOK)
}

// Apps only get in with a wallet key, whoever an IdentityX key belongs to.
func TestIdentityXKeys_AreRefused(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.CallKey(w.Owner.String(), "GET", "/wallets/"+s.Wallet, nil).Problem(http.StatusUnauthorized, "invalid-api-key")
}
