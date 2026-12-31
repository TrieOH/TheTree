package accounts_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"payssage/gen/db"
	"payssage/internal/features/accounts"
	"payssage/internal/features/audit_log"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestClosing_ComesBackTogether(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	key := w.NewKey(s.Wallet).Key
	old := w.ID(w.Call("POST", "/wallets", api.Object{"name": "Old"}))
	w.Call("POST", "/wallets/"+old+"/deletion", nil).Is(http.StatusNoContent)

	w.Call("POST", "/me/closing", nil).Is(http.StatusNoContent)
	if w.ClosedAt(w.Owner) == nil {
		t.Fatal("the account is still open in IdentityX")
	}
	w.CallKey(key, "GET", "/wallets/"+s.Wallet+"/sellers", nil).Is(http.StatusUnauthorized)
	// A token from before works for some minutes, and brings nothing back.
	w.Call("GET", "/wallets", nil).Is(http.StatusOK)
	w.RunJob("accounts.check", nil)
	w.Call("GET", "/wallets/"+s.Wallet, nil).Problem(http.StatusConflict, "wallet-deleted")

	w.Closed.Delete(w.Owner) // they signed in again
	var list struct{ Items []models.Wallet }
	w.Call("GET", "/wallets", nil).Into(http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].ID.String() != s.Wallet {
		t.Errorf("wallets = %+v, want only the one that went with the account", list.Items)
	}
	w.CallKey(key, "GET", "/wallets/"+s.Wallet+"/sellers", nil).Is(http.StatusOK)
}

func TestClosing_EveryReason(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.NewOrg()
	w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	refused := w.Call("POST", "/me/closing", nil)
	refused.Problem(http.StatusConflict, "account-in-use")
	if body := string(refused.Body); !strings.Contains(body, "organization Shows") || !strings.Contains(body, "in progress") {
		t.Errorf("reasons = %s, want both", body)
	}
	var preview models.Closing
	w.Call("GET", "/me/closing", nil).Into(http.StatusOK, &preview)
	if len(preview.Organizations) != 1 || len(preview.WalletsInProgress) != 1 || len(preview.Wallets) != 1 {
		t.Errorf("preview = %+v", preview)
	}
	if w.ClosedAt(w.Owner) != nil {
		t.Error("the account was closed")
	}
}

func TestClosing_IdentityXFails(t *testing.T) {
	for name, c := range map[string]struct {
		answer func(*api.API, http.ResponseWriter, uuid.UUID)
		status int
		open   bool
	}{
		"refuses": {func(_ *api.API, rw http.ResponseWriter, _ uuid.UUID) { rw.WriteHeader(http.StatusConflict) }, http.StatusConflict, true},
		"is down": {func(_ *api.API, rw http.ResponseWriter, _ uuid.UUID) { rw.WriteHeader(http.StatusBadGateway) }, http.StatusServiceUnavailable, true},
		"does it and is silent": {func(w *api.API, rw http.ResponseWriter, actor uuid.UUID) {
			w.Closed.Store(actor, time.Now())
			rw.WriteHeader(http.StatusBadGateway)
		}, http.StatusNoContent, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := api.New(t)
			wallet := w.ID(w.Call("POST", "/wallets", api.Object{"name": "Main"}))
			w.IdentityX = func(rw http.ResponseWriter, actor uuid.UUID) { c.answer(w, rw, actor) }
			w.Call("POST", "/me/closing", nil).Is(c.status)
			if open := w.Call("GET", "/wallets/"+wallet, nil).Status == http.StatusOK; open != c.open {
				t.Errorf("the wallet works = %v, want %v", open, c.open)
			}
		})
	}
}

// Someone closes their account in IdentityX, without Payssage.
func TestClosing_BehindOurBack(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	key := w.NewKey(s.Wallet).Key
	pix := w.Checkout(s, api.NewPix(s.Seller, "order-1"))
	at := time.Now().Add(-time.Hour)
	w.Closed.Store(w.Owner, at)
	w.RunJob("accounts.check", nil)
	w.CallKey(key, "GET", "/wallets/"+s.Wallet+"/sellers", nil).Is(http.StatusUnauthorized)
	if n := w.Count(`SELECT count(*) FROM intents WHERE id = $1`, pix.ID); n != 1 {
		t.Error("the open payment is gone")
	}

	// Both disappear at the same time.
	_, err := w.Pool.Exec(t.Context(), `UPDATE closed_accounts SET closed_at = closed_at - interval '30 days'`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.Pool.Exec(t.Context(), `UPDATE wallets SET deleted_at = deleted_at - interval '30 days'`)
	if err != nil {
		t.Fatal(err)
	}
	w.RunJob("deletion.erase", nil)
	w.RunJob("accounts.check", nil)
	if n := w.Count(`SELECT (SELECT count(*) FROM closed_accounts) + (SELECT count(*) FROM wallets WHERE id = $1)`, s.Wallet); n != 0 {
		t.Errorf("%d rows are left", n)
	}
}

// An account IdentityX doesn't know isn't a closed one, and doesn't keep the
// others from being checked.
func TestClosing_UnknownToIdentityX(t *testing.T) {
	w := api.New(t)
	wallet := w.ID(w.Call("POST", "/wallets", api.Object{"name": "Main"}))
	other := uuid.NewV7()
	w.ID(w.CallAs(other.String(), "POST", "/wallets", api.Object{"name": "Other"}))
	w.Unknown = w.Owner
	w.Closed.Store(other, time.Now())

	people, _ := w.NewPeople()
	queries := db.NewDB(w.Pool)
	err := accounts.New(accounts.Deps{DB: queries, IDX: people, Audit: audit_log.NewLog(queries, w.Jobs)}).Check(t.Context())
	if err == nil {
		t.Error("nobody is told that an account is unknown")
	}
	w.Call("GET", "/wallets/"+wallet, nil).Is(http.StatusOK)
	if n := w.Count(`SELECT count(*) FROM closed_accounts WHERE actor_id = $1`, other); n != 1 {
		t.Error("the closed account was missed")
	}
}
