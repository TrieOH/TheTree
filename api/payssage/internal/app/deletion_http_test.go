package app

import (
	"encoding/csv"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	"payssage/internal/fakes/mercadopago"
	"payssage/internal/features/deletion"
	"payssage/models"
)

func (w *world) count(query string, args ...any) (n int) {
	w.t.Helper()
	err := w.pool.QueryRow(w.t.Context(), query, args...).Scan(&n)
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

// deletedAgo moves a deletion into the past.
func (w *world) deletedAgo(table, id string, days int) {
	w.t.Helper()
	_, err := w.pool.Exec(w.t.Context(), `UPDATE `+table+` SET deleted_at = $1 WHERE id = $2`, time.Now().AddDate(0, 0, -days), id)
	if err != nil {
		w.t.Fatal(err)
	}
}

func TestDeletion_WalletOffAndBack(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	wallet, key := "/wallets/"+s.wallet, w.newKey(s.wallet).Key
	sale := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	open := w.checkout(s, newPix(s.seller, "order-2"))

	var preview models.Deletion
	w.call("GET", wallet+"/deletion", nil).into(http.StatusOK, &preview)
	if preview.Payments != 2 || preview.OpenPayments != 1 || preview.Sellers != 1 || time.Until(preview.ErasedAt) < 29*24*time.Hour {
		t.Errorf("preview = %+v", preview)
	}
	w.call("POST", wallet+"/deletion", nil).problem(http.StatusConflict, "payments-in-progress")
	w.call("POST", "/intents/"+open.ID.String()+"/cancel", nil).is(http.StatusOK)
	w.receive()
	w.callAs(uuid.NewV7().String(), "POST", wallet+"/deletion", nil).is(http.StatusForbidden)
	w.call("POST", wallet+"/deletion", nil).is(http.StatusNoContent)

	// Off, for the owner and for its keys.
	w.call("GET", wallet, nil).problem(http.StatusConflict, "wallet-deleted")
	w.call("POST", wallet+"/intents", newCard(s.seller, "order-3", "card-3")).problem(http.StatusConflict, "wallet-deleted")
	w.callKey(key, "GET", wallet+"/sellers", nil).is(http.StatusUnauthorized)
	var list struct{ Items []models.Wallet }
	w.call("GET", "/wallets", nil).into(http.StatusOK, &list)
	if len(list.Items) != 0 {
		t.Errorf("wallets = %+v, want none", list.Items)
	}
	w.call("GET", "/wallets?deleted=true", nil).into(http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].DeletedAt == nil {
		t.Errorf("deleted wallets = %+v, want the one", list.Items)
	}
	w.call("POST", "/wallets", object{"name": list.Items[0].Name}).problem(http.StatusConflict, "personal-wallet-taken")

	// A late dispute is still recorded, and the history can be taken out.
	w.outcome(sale, mercadopago.Disputed)
	w.receive()
	if n := w.count(`SELECT count(*) FROM disputes`); n != 1 {
		t.Errorf("%d disputes, want the late one", n)
	}
	w.call("GET", wallet+"/payments.csv", nil).is(http.StatusOK)

	w.call("DELETE", wallet+"/deletion", nil).is(http.StatusNoContent)
	w.call("DELETE", wallet+"/deletion", nil).is(http.StatusNotFound)
	w.callKey(key, "POST", wallet+"/intents", newCard(s.seller, "order-3", "card-3")).is(http.StatusCreated)
}

func TestDeletion_ErasedAfter30Days(t *testing.T) {
	w := newWorld(t)
	s, other := w.newShop(), w.newShop()
	intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	body := newCard(s.seller, "order-2", "card-2")
	body["group"] = object{"id": "summer"}
	w.checkout(s, body)
	w.checkout(other, newCard(other.seller, "order-1", "card-3"))
	w.call("POST", "/intents/"+intent.ID.String()+"/refunds", object{"idempotency_key": "all"}).is(http.StatusCreated)
	w.receive()
	w.call("POST", "/wallets/"+s.wallet+"/deletion", nil).is(http.StatusNoContent)
	w.jobs.run(t)

	w.deletedAgo("wallets", s.wallet, 29)
	w.runJob(libjobs.New(deletion.EraseJob, nil))
	if w.count(`SELECT count(*) FROM intents WHERE wallet_id = $1`, s.wallet) != 2 {
		t.Fatal("erased before its time")
	}
	w.deletedAgo("wallets", s.wallet, 31)
	w.call("DELETE", "/wallets/"+s.wallet+"/deletion", nil).is(http.StatusNotFound)
	w.runJob(libjobs.New(deletion.EraseJob, nil))
	for _, table := range []string{"intents", "sellers", "collectors", "webhook_endpoints", "webhook_events", "groups", "seller_connections"} {
		if n := w.count(`SELECT count(*) FROM `+table+` WHERE wallet_id = $1`, s.wallet); n != 0 {
			t.Errorf("%d %s are left", n, table)
		}
	}
	if n := w.count(`SELECT count(*) FROM notifications WHERE details::text LIKE '%' || $1 || '%'`, s.wallet); n != 0 {
		t.Errorf("%d notifications are left", n)
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE wallet_id = $1 AND action IN ('wallet.deleted', 'wallet.erased', 'payment.refunded')`, s.wallet); n != 3 {
		t.Errorf("%d of 3 audit entries are left", n)
	}
	if n := w.count(`SELECT count(*) FROM intents WHERE wallet_id = $1`, other.wallet); n != 1 {
		t.Error("another wallet lost a payment")
	}
}

func TestDeletion_Organization(t *testing.T) {
	w := newWorld(t)
	org := w.newOrg()
	admin := w.join(org, "admin")
	path := "/organizations/" + org
	s := shop{wallet: w.id(w.call("POST", "/wallets", object{"name": "Main", "organization_id": org}))}
	gone := w.id(w.call("POST", "/wallets", object{"name": "Old", "organization_id": org}))
	w.call("POST", "/wallets/"+gone+"/deletion", nil).is(http.StatusNoContent)
	key := w.newKey(s.wallet).Key

	w.callAs(admin.String(), "POST", path+"/deletion", nil).is(http.StatusForbidden)
	w.call("POST", path+"/deletion", nil).is(http.StatusNoContent)
	w.callAs(admin.String(), "GET", path+"/members", nil).problem(http.StatusConflict, "organization-deleted")
	w.callAs(admin.String(), "GET", "/wallets/"+s.wallet, nil).problem(http.StatusConflict, "wallet-deleted")
	w.callKey(key, "GET", "/wallets/"+s.wallet+"/sellers", nil).is(http.StatusUnauthorized)
	w.jobs.run(t)
	if got := w.notifications(admin, "?limit=1"); got.Items[0].Kind != models.NotificationDeleted {
		t.Errorf("notifications = %+v, want the deletion", got.Items)
	}

	// Its wallets come back with it, but not one that was deleted before.
	w.call("DELETE", path+"/deletion", nil).is(http.StatusNoContent)
	w.callAs(admin.String(), "GET", "/wallets/"+s.wallet, nil).is(http.StatusOK)
	w.call("GET", "/wallets/"+gone, nil).problem(http.StatusConflict, "wallet-deleted")

	w.call("POST", path+"/deletion", nil).is(http.StatusNoContent)
	w.deletedAgo("organizations", org, 31)
	w.runJob(libjobs.New(deletion.EraseJob, nil))
	if n := w.count(`SELECT (SELECT count(*) FROM organizations) + (SELECT count(*) FROM wallets) + (SELECT count(*) FROM org_members)`); n != 0 {
		t.Errorf("%d rows are left", n)
	}
}

// A payment and a deletion at the same time: one of them has to lose.
func TestDeletion_WhilePaying(t *testing.T) {
	w := newWorld(t)
	for range 10 {
		s := w.newShop()
		var pay, remove answer
		var wg sync.WaitGroup
		wg.Go(func() { pay = w.call("POST", "/wallets/"+s.wallet+"/intents", newPix(s.seller, "order-1")) })
		wg.Go(func() { remove = w.call("POST", "/wallets/"+s.wallet+"/deletion", nil) })
		wg.Wait()
		if (pay.Status == http.StatusCreated) == (remove.Status == http.StatusNoContent) {
			t.Fatalf("paying = %d and deleting = %d: %s %s", pay.Status, remove.Status, pay.Body, remove.Body)
		}
	}
}

func TestExport(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.checkout(s, newCard(s.seller, "=cmd()", "card-1"))
	w.checkout(s, newPix(s.seller, "order-2"))
	file := w.call("GET", "/wallets/"+s.wallet+"/payments.csv", nil)
	file.is(http.StatusOK)
	rows, err := csv.NewReader(strings.NewReader(string(file.Body))).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows = %v (%v), want two payments", rows, err)
	}
	if rows[0][0] != "id" || rows[1][1] != "'=cmd()" || rows[1][7] != "succeeded" || rows[1][10] != "5000" || rows[2][1] != "order-2" {
		t.Errorf("rows = %v", rows)
	}
	w.callAs(uuid.NewV7().String(), "GET", "/wallets/"+s.wallet+"/payments.csv", nil).is(http.StatusForbidden)
}

// Erasing a wallet, on its own or with its owner's account, disconnects its
// sellers the same way: at the provider only when no other wallet uses them.
func TestDeletion_SellersLeaveWithTheWallet(t *testing.T) {
	const shared, alone = 9000000700, 9000000701
	for name, remove := range map[string]func(w *world, wallet string){
		"the wallet": func(w *world, wallet string) {
			w.call("POST", "/wallets/"+wallet+"/deletion", nil).is(http.StatusNoContent)
		},
		"the account": func(w *world, _ string) { w.call("POST", "/me/closing", nil).is(http.StatusNoContent) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			gone := shop{wallet: w.id(w.call("POST", "/wallets", object{"name": "gone"}))}
			w.connect(gone.wallet, shared)
			w.connect(gone.wallet, alone)
			other := uuid.NewV7().String()
			var kept models.Wallet
			w.callAs(other, "POST", "/wallets", object{"name": "kept"}).into(http.StatusCreated, &kept)
			_, err := w.pool.Exec(t.Context(), `UPDATE wallets SET owner_id = $1 WHERE id = $2`, w.owner, kept.ID)
			if err != nil {
				t.Fatal(err)
			}
			stays := shop{wallet: kept.ID.String()}
			stays.seller = w.connect(stays.wallet, shared)
			_, err = w.pool.Exec(t.Context(), `UPDATE wallets SET owner_id = $1 WHERE id = $2`, other, kept.ID)
			if err != nil {
				t.Fatal(err)
			}

			remove(w, gone.wallet)
			w.receive()
			if w.disconnects(shared, "app")+w.disconnects(alone, "app") != 0 {
				t.Error("disconnected while the wallet can still be restored")
			}
			w.deletedAgo("wallets", gone.wallet, 31)
			w.runJob(libjobs.New(deletion.EraseJob, nil))
			w.receive()
			if w.count(`SELECT count(*) FROM wallets WHERE id = $1`, gone.wallet) != 0 {
				t.Fatal("the wallet is still there")
			}
			if w.disconnects(shared, "app") != 0 || w.disconnects(alone, "app") != 1 {
				t.Errorf("disconnected the shared account %d times and the other %d, want 0 and 1", w.disconnects(shared, "app"), w.disconnects(alone, "app"))
			}
			paid := w.callAs(other, "POST", "/wallets/"+stays.wallet+"/intents", newCard(stays.seller, "1", "card-1"))
			if paid.Status != http.StatusCreated {
				t.Errorf("the other wallet can't sell any more: %s", paid.Body)
			}
		})
	}
}
