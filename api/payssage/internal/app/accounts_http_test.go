package app

import (
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	"payssage/gen/db"
	"payssage/internal/audit"
	"payssage/internal/features/accounts"
	"payssage/internal/features/deletion"
	"payssage/models"
)

func TestClosing_ComesBackTogether(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	key := w.newKey(s.wallet).Key
	old := w.id(w.call("POST", "/wallets", object{"name": "Old"}))
	w.call("POST", "/wallets/"+old+"/deletion", nil).is(http.StatusNoContent)

	w.call("POST", "/me/closing", nil).is(http.StatusNoContent)
	if w.closedAt(w.owner) == nil {
		t.Fatal("the account is still open in IdentityX")
	}
	w.callKey(key, "GET", "/wallets/"+s.wallet+"/sellers", nil).is(http.StatusUnauthorized)
	// A token from before works for some minutes, and brings nothing back.
	w.call("GET", "/wallets", nil).is(http.StatusOK)
	w.runJob(libjobs.New(accounts.CheckJob, nil))
	w.call("GET", "/wallets/"+s.wallet, nil).problem(http.StatusConflict, "wallet-deleted")

	w.closed.Delete(w.owner) // they signed in again
	var list struct{ Items []models.Wallet }
	w.call("GET", "/wallets", nil).into(http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].ID.String() != s.wallet {
		t.Errorf("wallets = %+v, want only the one that went with the account", list.Items)
	}
	w.callKey(key, "GET", "/wallets/"+s.wallet+"/sellers", nil).is(http.StatusOK)
}

func TestClosing_EveryReason(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.newOrg()
	w.checkout(s, newPix(s.seller, "order-1"))
	refused := w.call("POST", "/me/closing", nil)
	refused.problem(http.StatusConflict, "account-in-use")
	if body := string(refused.Body); !strings.Contains(body, "organization Shows") || !strings.Contains(body, "in progress") {
		t.Errorf("reasons = %s, want both", body)
	}
	var preview models.Closing
	w.call("GET", "/me/closing", nil).into(http.StatusOK, &preview)
	if len(preview.Organizations) != 1 || len(preview.WalletsInProgress) != 1 || len(preview.Wallets) != 1 {
		t.Errorf("preview = %+v", preview)
	}
	if w.closedAt(w.owner) != nil {
		t.Error("the account was closed")
	}
}

func TestClosing_IdentityXFails(t *testing.T) {
	for name, c := range map[string]struct {
		answer func(*world, http.ResponseWriter, uuid.UUID)
		status int
		open   bool
	}{
		"refuses": {func(_ *world, rw http.ResponseWriter, _ uuid.UUID) { rw.WriteHeader(http.StatusConflict) }, http.StatusConflict, true},
		"is down": {func(_ *world, rw http.ResponseWriter, _ uuid.UUID) { rw.WriteHeader(http.StatusBadGateway) }, http.StatusServiceUnavailable, true},
		"does it and is silent": {func(w *world, rw http.ResponseWriter, actor uuid.UUID) {
			w.closed.Store(actor, time.Now())
			rw.WriteHeader(http.StatusBadGateway)
		}, http.StatusNoContent, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			wallet := w.id(w.call("POST", "/wallets", object{"name": "Main"}))
			w.identityX = func(rw http.ResponseWriter, actor uuid.UUID) { c.answer(w, rw, actor) }
			w.call("POST", "/me/closing", nil).is(c.status)
			if open := w.call("GET", "/wallets/"+wallet, nil).Status == http.StatusOK; open != c.open {
				t.Errorf("the wallet works = %v, want %v", open, c.open)
			}
		})
	}
}

// Someone closes their account in IdentityX, without Payssage.
func TestClosing_BehindOurBack(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	key := w.newKey(s.wallet).Key
	pix := w.checkout(s, newPix(s.seller, "order-1"))
	at := time.Now().Add(-time.Hour)
	w.closed.Store(w.owner, at)
	w.runJob(libjobs.New(accounts.CheckJob, nil))
	w.callKey(key, "GET", "/wallets/"+s.wallet+"/sellers", nil).is(http.StatusUnauthorized)
	if n := w.count(`SELECT count(*) FROM intents WHERE id = $1`, pix.ID); n != 1 {
		t.Error("the open payment is gone")
	}

	// Both disappear at the same time.
	_, err := w.pool.Exec(t.Context(), `UPDATE closed_accounts SET closed_at = closed_at - interval '30 days'`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.pool.Exec(t.Context(), `UPDATE wallets SET deleted_at = deleted_at - interval '30 days'`)
	if err != nil {
		t.Fatal(err)
	}
	w.runJob(libjobs.New(deletion.EraseJob, nil))
	w.runJob(libjobs.New(accounts.CheckJob, nil))
	if n := w.count(`SELECT (SELECT count(*) FROM closed_accounts) + (SELECT count(*) FROM wallets WHERE id = $1)`, s.wallet); n != 0 {
		t.Errorf("%d rows are left", n)
	}
}

// An account IdentityX doesn't know isn't a closed one, and doesn't keep the
// others from being checked.
func TestClosing_UnknownToIdentityX(t *testing.T) {
	w := newWorld(t)
	wallet := w.id(w.call("POST", "/wallets", object{"name": "Main"}))
	other := uuid.NewV7()
	w.id(w.callAs(other.String(), "POST", "/wallets", object{"name": "Other"}))
	w.unknown = w.owner
	w.closed.Store(other, time.Now())

	people, _ := w.newPeople()
	queries := db.NewDB(w.pool)
	err := accounts.New(accounts.Deps{DB: queries, IDX: people, Audit: audit.New(queries, w.jobs)}).Check(t.Context())
	if err == nil {
		t.Error("nobody is told that an account is unknown")
	}
	w.call("GET", "/wallets/"+wallet, nil).is(http.StatusOK)
	if n := w.count(`SELECT count(*) FROM closed_accounts WHERE actor_id = $1`, other); n != 1 {
		t.Error("the closed account was missed")
	}
}
