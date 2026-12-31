package deletion_test

import (
	"encoding/csv"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

// deletedAgo moves a deletion into the past.
func deletedAgo(w *api.API, table, id string, days int) {
	w.T.Helper()
	_, err := w.Pool.Exec(w.T.Context(), `UPDATE `+table+` SET deleted_at = $1 WHERE id = $2`, time.Now().AddDate(0, 0, -days), id)
	if err != nil {
		w.T.Fatal(err)
	}
}

func TestDeletion_WalletOffAndBack(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	wallet, key := "/wallets/"+s.Wallet, w.NewKey(s.Wallet).Key
	sale := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	open := w.Checkout(s, api.NewPix(s.Seller, "order-2"))

	var preview models.Deletion
	w.Call("GET", wallet+"/deletion", nil).Into(http.StatusOK, &preview)
	if preview.Payments != 2 || preview.OpenPayments != 1 || preview.Sellers != 1 || time.Until(preview.ErasedAt) < 29*24*time.Hour {
		t.Errorf("preview = %+v", preview)
	}
	w.Call("POST", wallet+"/deletion", nil).Problem(http.StatusConflict, "payments-in-progress")
	w.Call("POST", "/intents/"+open.ID.String()+"/cancel", nil).Is(http.StatusOK)
	w.Receive()
	w.CallAs(uuid.NewV7().String(), "POST", wallet+"/deletion", nil).Is(http.StatusForbidden)
	w.Call("POST", wallet+"/deletion", nil).Is(http.StatusNoContent)

	// Off, for the owner and for its keys.
	w.Call("GET", wallet, nil).Problem(http.StatusConflict, "wallet-deleted")
	w.Call("POST", wallet+"/intents", api.NewCard(s.Seller, "order-3", "card-3")).Problem(http.StatusConflict, "wallet-deleted")
	w.CallKey(key, "GET", wallet+"/sellers", nil).Is(http.StatusUnauthorized)
	var list struct{ Items []models.Wallet }
	w.Call("GET", "/wallets", nil).Into(http.StatusOK, &list)
	if len(list.Items) != 0 {
		t.Errorf("wallets = %+v, want none", list.Items)
	}
	w.Call("GET", "/wallets?deleted=true", nil).Into(http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].DeletedAt == nil {
		t.Errorf("deleted wallets = %+v, want the one", list.Items)
	}
	w.Call("POST", "/wallets", api.Object{"name": list.Items[0].Name}).Problem(http.StatusConflict, "personal-wallet-taken")

	// A late dispute is still recorded, and the history can be taken out.
	w.Outcome(sale, mercadopago.Disputed)
	w.Receive()
	if n := w.Count(`SELECT count(*) FROM disputes`); n != 1 {
		t.Errorf("%d disputes, want the late one", n)
	}
	w.Call("GET", wallet+"/payments.csv", nil).Is(http.StatusOK)

	w.Call("DELETE", wallet+"/deletion", nil).Is(http.StatusNoContent)
	w.Call("DELETE", wallet+"/deletion", nil).Is(http.StatusNotFound)
	w.CallKey(key, "POST", wallet+"/intents", api.NewCard(s.Seller, "order-3", "card-3")).Is(http.StatusCreated)
}

func TestDeletion_ErasedAfter30Days(t *testing.T) {
	w := api.New(t)
	s, other := w.NewShop(), w.NewShop()
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	body := api.NewCard(s.Seller, "order-2", "card-2")
	body["group"] = api.Object{"id": "summer"}
	w.Checkout(s, body)
	w.Checkout(other, api.NewCard(other.Seller, "order-1", "card-3"))
	w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
	w.Receive()
	w.Call("POST", "/wallets/"+s.Wallet+"/deletion", nil).Is(http.StatusNoContent)
	w.Jobs.Work(t)

	deletedAgo(w, "wallets", s.Wallet, 29)
	w.RunJob("deletion.erase", nil)
	if w.Count(`SELECT count(*) FROM intents WHERE wallet_id = $1`, s.Wallet) != 2 {
		t.Fatal("erased before its time")
	}
	deletedAgo(w, "wallets", s.Wallet, 31)
	w.Call("DELETE", "/wallets/"+s.Wallet+"/deletion", nil).Is(http.StatusNotFound)
	w.RunJob("deletion.erase", nil)
	for _, table := range []string{"intents", "sellers", "collectors", "webhook_endpoints", "webhook_events", "groups", "seller_connections"} {
		if n := w.Count(`SELECT count(*) FROM `+table+` WHERE wallet_id = $1`, s.Wallet); n != 0 {
			t.Errorf("%d %s are left", n, table)
		}
	}
	if n := w.Count(`SELECT count(*) FROM notifications WHERE details::text LIKE '%' || $1 || '%'`, s.Wallet); n != 0 {
		t.Errorf("%d notifications are left", n)
	}
	if n := w.Count(`SELECT count(*) FROM audit_log WHERE wallet_id = $1 AND action IN ('wallet.deleted', 'wallet.erased', 'payment.refunded')`, s.Wallet); n != 3 {
		t.Errorf("%d of 3 audit entries are left", n)
	}
	if n := w.Count(`SELECT count(*) FROM intents WHERE wallet_id = $1`, other.Wallet); n != 1 {
		t.Error("another wallet lost a payment")
	}
}

func TestDeletion_Organization(t *testing.T) {
	w := api.New(t)
	org := w.NewOrg()
	admin := w.Join(org, "admin")
	path := "/organizations/" + org
	s := api.Shop{Wallet: w.ID(w.Call("POST", "/wallets", api.Object{"name": "Main", "organization_id": org}))}
	gone := w.ID(w.Call("POST", "/wallets", api.Object{"name": "Old", "organization_id": org}))
	w.Call("POST", "/wallets/"+gone+"/deletion", nil).Is(http.StatusNoContent)
	key := w.NewKey(s.Wallet).Key

	w.CallAs(admin.String(), "POST", path+"/deletion", nil).Is(http.StatusForbidden)
	w.Call("POST", path+"/deletion", nil).Is(http.StatusNoContent)
	w.CallAs(admin.String(), "GET", path+"/members", nil).Problem(http.StatusConflict, "organization-deleted")
	w.CallAs(admin.String(), "GET", "/wallets/"+s.Wallet, nil).Problem(http.StatusConflict, "wallet-deleted")
	w.CallKey(key, "GET", "/wallets/"+s.Wallet+"/sellers", nil).Is(http.StatusUnauthorized)
	w.Jobs.Work(t)
	if got := w.Notifications(admin, "?limit=1"); got.Items[0].Kind != models.NotificationDeleted {
		t.Errorf("notifications = %+v, want the deletion", got.Items)
	}

	// Its wallets come back with it, but not one that was deleted before.
	w.Call("DELETE", path+"/deletion", nil).Is(http.StatusNoContent)
	w.CallAs(admin.String(), "GET", "/wallets/"+s.Wallet, nil).Is(http.StatusOK)
	w.Call("GET", "/wallets/"+gone, nil).Problem(http.StatusConflict, "wallet-deleted")

	w.Call("POST", path+"/deletion", nil).Is(http.StatusNoContent)
	deletedAgo(w, "organizations", org, 31)
	w.RunJob("deletion.erase", nil)
	if n := w.Count(`SELECT (SELECT count(*) FROM organizations) + (SELECT count(*) FROM wallets) + (SELECT count(*) FROM org_members)`); n != 0 {
		t.Errorf("%d rows are left", n)
	}
}

// A payment and a deletion at the same time: one of them has to lose.
func TestDeletion_WhilePaying(t *testing.T) {
	w := api.New(t)
	for range 10 {
		s := w.NewShop()
		var pay, remove api.Answer
		var wg sync.WaitGroup
		wg.Go(func() { pay = w.Call("POST", "/wallets/"+s.Wallet+"/intents", api.NewPix(s.Seller, "order-1")) })
		wg.Go(func() { remove = w.Call("POST", "/wallets/"+s.Wallet+"/deletion", nil) })
		wg.Wait()
		if (pay.Status == http.StatusCreated) == (remove.Status == http.StatusNoContent) {
			t.Fatalf("paying = %d and deleting = %d: %s %s", pay.Status, remove.Status, pay.Body, remove.Body)
		}
	}
}

func TestExport(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.Checkout(s, api.NewCard(s.Seller, "=cmd()", "card-1"))
	w.Checkout(s, api.NewPix(s.Seller, "order-2"))
	file := w.Call("GET", "/wallets/"+s.Wallet+"/payments.csv", nil)
	file.Is(http.StatusOK)
	rows, err := csv.NewReader(strings.NewReader(string(file.Body))).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows = %v (%v), want two payments", rows, err)
	}
	if rows[0][0] != "id" || rows[1][1] != "'=cmd()" || rows[1][7] != "succeeded" || rows[1][10] != "5000" || rows[2][1] != "order-2" {
		t.Errorf("rows = %v", rows)
	}
	w.CallAs(uuid.NewV7().String(), "GET", "/wallets/"+s.Wallet+"/payments.csv", nil).Is(http.StatusForbidden)
}

// Erasing a wallet, on its own or with its owner's account, disconnects its
// sellers the same way: at the provider only when no other wallet uses them.
func TestDeletion_SellersLeaveWithTheWallet(t *testing.T) {
	const shared, alone = 9000000700, 9000000701
	for name, remove := range map[string]func(w *api.API, wallet string){
		"the wallet": func(w *api.API, wallet string) {
			w.Call("POST", "/wallets/"+wallet+"/deletion", nil).Is(http.StatusNoContent)
		},
		"the account": func(w *api.API, _ string) { w.Call("POST", "/me/closing", nil).Is(http.StatusNoContent) },
	} {
		t.Run(name, func(t *testing.T) {
			w := api.New(t)
			gone := api.Shop{Wallet: w.ID(w.Call("POST", "/wallets", api.Object{"name": "gone"}))}
			w.Connect(gone.Wallet, shared)
			w.Connect(gone.Wallet, alone)
			other := uuid.NewV7().String()
			var kept models.Wallet
			w.CallAs(other, "POST", "/wallets", api.Object{"name": "kept"}).Into(http.StatusCreated, &kept)
			_, err := w.Pool.Exec(t.Context(), `UPDATE wallets SET owner_id = $1 WHERE id = $2`, w.Owner, kept.ID)
			if err != nil {
				t.Fatal(err)
			}
			stays := api.Shop{Wallet: kept.ID.String()}
			stays.Seller = w.Connect(stays.Wallet, shared)
			_, err = w.Pool.Exec(t.Context(), `UPDATE wallets SET owner_id = $1 WHERE id = $2`, other, kept.ID)
			if err != nil {
				t.Fatal(err)
			}

			remove(w, gone.Wallet)
			w.Receive()
			if w.Disconnects(shared, "app")+w.Disconnects(alone, "app") != 0 {
				t.Error("disconnected while the wallet can still be restored")
			}
			deletedAgo(w, "wallets", gone.Wallet, 31)
			w.RunJob("deletion.erase", nil)
			w.Receive()
			if w.Count(`SELECT count(*) FROM wallets WHERE id = $1`, gone.Wallet) != 0 {
				t.Fatal("the wallet is still there")
			}
			if w.Disconnects(shared, "app") != 0 || w.Disconnects(alone, "app") != 1 {
				t.Errorf("disconnected the shared account %d times and the other %d, want 0 and 1", w.Disconnects(shared, "app"), w.Disconnects(alone, "app"))
			}
			paid := w.CallAs(other, "POST", "/wallets/"+stays.Wallet+"/intents", api.NewCard(stays.Seller, "1", "card-1"))
			if paid.Status != http.StatusCreated {
				t.Errorf("the other wallet can't sell any more: %s", paid.Body)
			}
		})
	}
}
