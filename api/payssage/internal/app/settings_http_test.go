package app

import (
	"net/http"
	"testing"
	"uuid"

	"payssage/models"
)

func TestSettings(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	settings := "/wallets/" + s.wallet + "/settings"

	var wallet models.Wallet
	w.call("PATCH", settings, object{"name": "Shows", "fee_bps": 300, "refunds_allowed": false, "card_attempt_limit": 2, "default_deadline_minutes": 10}).
		into(http.StatusOK, &wallet)
	if wallet.Name != "Shows" || wallet.FeeBps != 300 || wallet.RefundsAllowed || wallet.CardAttemptLimit != 2 || *wallet.DefaultDeadlineMinutes != 10 {
		t.Fatalf("wallet = %+v", wallet)
	}
	// What's left out stays, and 0 is a value like any other.
	var after models.Wallet
	w.call("PATCH", settings, object{"fee_bps": 0, "default_deadline_minutes": 0}).into(http.StatusOK, &after)
	if after.FeeBps != 0 || after.DefaultDeadlineMinutes != nil || after.Name != "Shows" || after.CardAttemptLimit != 2 {
		t.Fatalf("wallet = %+v", after)
	}

	for _, bad := range []object{{"name": ""}, {"fee_bps": -1}, {"fee_bps": 10001}, {"card_attempt_limit": 0}, {"card_attempt_limit": 16}, {"default_deadline_minutes": -1}} {
		w.call("PATCH", settings, bad).problem(http.StatusBadRequest, "validation")
	}
	other := w.id(w.call("POST", "/wallets", object{"name": "Other"}))
	w.call("PATCH", "/wallets/"+other+"/settings", object{"name": "Shows"}).problem(http.StatusConflict, "personal-wallet-taken")
	w.call("PATCH", "/wallets/"+other+"/settings", object{"fee_bps": 1}).problem(http.StatusConflict, "fee-needs-collector")
	w.callAs(uuid.NewV7().String(), "PATCH", settings, object{"name": "Mine"}).is(http.StatusForbidden)
	w.callKey(w.newKey(s.wallet).Key, "PATCH", settings, object{"refunds_allowed": true}).is(http.StatusUnauthorized)
}

func TestSettings_RefundsNeedTwoYeses(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	key := w.newKey(s.wallet)
	w.call("PATCH", "/wallets/"+s.wallet+"/keys/"+key.ID.String(), object{"can_refund": true}).is(http.StatusOK)
	w.call("PATCH", "/wallets/"+s.wallet+"/settings", object{"refunds_allowed": false}).is(http.StatusOK)
	refund := "/intents/" + w.checkout(s, univentsCard(s.seller, "order-1", "card-1")).ID.String() + "/refund"

	w.callKey(key.Key, "POST", refund, nil).problem(http.StatusForbidden, "insufficient-role")
	w.callKey(w.owner.String(), "POST", refund, nil).problem(http.StatusForbidden, "insufficient-role") // Univents' key
	w.call("POST", refund, nil).is(http.StatusOK)                                                       // a person still can
}

func TestSettings_CardAttempts(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.call("PATCH", "/wallets/"+s.wallet+"/settings", object{"card_attempt_limit": 2}).is(http.StatusOK)
	order := func(int) string { return "order-1" }
	w.tryCards(s, 2, order, fullBuyer()).is(http.StatusCreated)
	w.tryCards(s, 1, order, fullBuyer()).problem(http.StatusTooManyRequests, "too-many-cards")
}
