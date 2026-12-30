package wallets_test

import (
	"net/http"
	"testing"
	"uuid"

	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestSettings(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	settings := "/wallets/" + s.Wallet + "/settings"

	var wallet models.Wallet
	w.Call("PATCH", settings, api.Object{"name": "Shows", "fee_bps": 300, "refunds_allowed": false, "card_attempt_limit": 2, "default_deadline_minutes": 10}).
		Into(http.StatusOK, &wallet)
	if wallet.Name != "Shows" || wallet.FeeBps != 300 || wallet.RefundsAllowed || wallet.CardAttemptLimit != 2 || *wallet.DefaultDeadlineMinutes != 10 {
		t.Fatalf("wallet = %+v", wallet)
	}
	// What's left out stays, and 0 is a value like any other.
	var after models.Wallet
	w.Call("PATCH", settings, api.Object{"fee_bps": 0, "default_deadline_minutes": 0}).Into(http.StatusOK, &after)
	if after.FeeBps != 0 || after.DefaultDeadlineMinutes != nil || after.Name != "Shows" || after.CardAttemptLimit != 2 {
		t.Fatalf("wallet = %+v", after)
	}

	// Null clears the deadline, and leaving it out keeps it.
	w.Call("PATCH", settings, api.Object{"default_deadline_minutes": 10}).Is(http.StatusOK)
	var kept, cleared models.Wallet
	w.Call("PATCH", settings, api.Object{"card_attempt_limit": 2}).Into(http.StatusOK, &kept)
	w.Call("PATCH", settings, api.Object{"default_deadline_minutes": nil}).Into(http.StatusOK, &cleared)
	if kept.DefaultDeadlineMinutes == nil || cleared.DefaultDeadlineMinutes != nil {
		t.Fatalf("kept = %+v, cleared = %+v", kept, cleared)
	}

	for _, bad := range []api.Object{{"name": ""}, {"fee_bps": -1}, {"fee_bps": 10001}, {"card_attempt_limit": 0}, {"card_attempt_limit": 16}, {"default_deadline_minutes": -1}} {
		w.Call("PATCH", settings, bad).Problem(http.StatusBadRequest, "validation")
	}
	other := w.ID(w.Call("POST", "/wallets", api.Object{"name": "Other"}))
	w.Call("PATCH", "/wallets/"+other+"/settings", api.Object{"name": "Shows"}).Problem(http.StatusConflict, "personal-wallet-taken")
	w.Call("PATCH", "/wallets/"+other+"/settings", api.Object{"fee_bps": 1}).Problem(http.StatusConflict, "fee-needs-collector")
	w.CallAs(uuid.NewV7().String(), "PATCH", settings, api.Object{"name": "Mine"}).Is(http.StatusForbidden)
	w.CallKey(w.NewKey(s.Wallet).Key, "PATCH", settings, api.Object{"refunds_allowed": true}).Is(http.StatusUnauthorized)
}

func TestSettings_RefundsNeedTwoYeses(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	key := w.NewKey(s.Wallet)
	w.Call("PATCH", "/wallets/"+s.Wallet+"/keys/"+key.ID.String(), api.Object{"can_refund": true}).Is(http.StatusOK)
	w.Call("PATCH", "/wallets/"+s.Wallet+"/settings", api.Object{"refunds_allowed": false}).Is(http.StatusOK)
	refund := "/intents/" + w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1")).ID.String() + "/refunds"

	w.CallKey(key.Key, "POST", refund, api.Object{"idempotency_key": "all"}).Problem(http.StatusForbidden, "insufficient-role")
	w.Call("POST", refund, api.Object{"idempotency_key": "all"}).Is(http.StatusCreated) // a person still can
}

func TestSettings_CardAttempts(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.Call("PATCH", "/wallets/"+s.Wallet+"/settings", api.Object{"card_attempt_limit": 2}).Is(http.StatusOK)
	order := func(int) string { return "order-1" }
	w.TryCards(s, 2, order, api.FullBuyer()).Is(http.StatusCreated)
	w.TryCards(s, 1, order, api.FullBuyer()).Problem(http.StatusTooManyRequests, "too-many-cards")
}
