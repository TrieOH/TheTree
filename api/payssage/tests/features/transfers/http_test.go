package transfers_test

import (
	"net/http"
	"testing"
	"uuid"

	"payssage/internal/testsetup/api"
	"payssage/models"

	"github.com/TrieOH/TheTree/sdk/go/IdentityX/idxtest"
)

func offerWallet(w *api.API, as *idxtest.Person, wallet string, to api.Object) api.Answer {
	w.T.Helper()
	return w.CallAs(as, "POST", "/wallets/"+wallet+"/transfer", to)
}

func accept(w *api.API, as *idxtest.Person, a api.Answer) api.Answer {
	w.T.Helper()
	return w.CallAs(as, "POST", "/me/transfers/"+a.ID()+"/accept", nil)
}

func TestWalletTransfer_IntoAnOrganizationAndOut(t *testing.T) {
	w := api.New(t)
	org := w.NewOrg() // of w.owner
	admin, person := w.Join(org, "admin"), w.Join(org, "member")
	s := w.NewShop()
	key := w.NewKey(s.Wallet)
	_, err := w.DB.Pool.Exec(t.Context(), `UPDATE wallets SET owner_id = $1 WHERE id = $2`, person.ID, s.Wallet)
	if err != nil {
		t.Fatal(err)
	}

	// Only to a place the owner is in, and only by the owner.
	offerWallet(w, person, s.Wallet, api.Object{"organization_id": uuid.NewV7()}).Is(http.StatusNotFound)
	offerWallet(w, person, s.Wallet, api.Object{"member_id": admin.ID}).Problem(http.StatusBadRequest, "validation")
	offerWallet(w, person, s.Wallet, api.Object{}).Problem(http.StatusBadRequest, "validation")
	offerWallet(w, admin, s.Wallet, api.Object{"organization_id": org}).Is(http.StatusForbidden)

	offer := offerWallet(w, person, s.Wallet, api.Object{"organization_id": org})
	offerWallet(w, person, s.Wallet, api.Object{"organization_id": org}).Problem(http.StatusConflict, "transfer-pending")
	accept(w, person, offer).Is(http.StatusNotFound) // a member can't answer for the organization
	w.CallAs(admin, "GET", "/wallets/"+s.Wallet, nil).Is(http.StatusForbidden)
	accept(w, admin, offer).Is(http.StatusNoContent)

	var wallet models.Wallet
	w.CallAs(admin, "GET", "/wallets/"+s.Wallet, nil).Into(http.StatusOK, &wallet)
	if wallet.OwnerID != w.Owner.ID || wallet.OrganizationID == nil || wallet.OrganizationID.String() != org {
		t.Errorf("wallet = %+v, want it in the organization", wallet)
	}
	// The one who gave it is only a member there now, and the app didn't stop.
	w.CallAs(person, "GET", "/wallets/"+s.Wallet+"/keys", nil).Is(http.StatusForbidden)
	w.CallKey(key.Key, "POST", "/wallets/"+s.Wallet+"/intents", api.NewCard(s.Seller, "order-1", "card-1")).Is(http.StatusCreated)
	w.Jobs.Work(t)
	if got := w.Notifications(person, "?limit=1"); got.Items[0].Kind != models.NotificationTransferAccepted {
		t.Errorf("notifications = %+v, want that it was accepted", got.Items)
	}
	for who, wants := range map[*idxtest.Person]bool{w.Owner: true, admin: true, person: false} {
		told := false
		for _, n := range w.Notifications(who, "").Items {
			told = told || n.Kind == models.NotificationReplaceKeys
		}
		if told != wants {
			t.Errorf("%s was told to replace the keys = %v, want %v", who.Email, told, wants)
		}
	}

	// And back out, to a member.
	offerWallet(w, admin, s.Wallet, api.Object{"member_id": person.ID}).Is(http.StatusForbidden)
	offerWallet(w, w.Owner, s.Wallet, api.Object{"member_id": uuid.NewV7()}).Problem(http.StatusBadRequest, "not-org-member")
	out := offerWallet(w, w.Owner, s.Wallet, api.Object{"member_id": person.ID})
	accept(w, admin, out).Is(http.StatusNotFound)
	accept(w, person, out).Is(http.StatusNoContent)
	w.Call("GET", "/wallets/"+s.Wallet, nil).Is(http.StatusForbidden)
	w.CallAs(person, "GET", "/wallets/"+s.Wallet+"/keys", nil).Is(http.StatusOK)
	api.Entry(t, w.AuditLog(w.Owner, "/organizations/"+org+"/audit-log"), models.AuditWalletTransferred)
}

// An offer is only good while who made it still owns the wallet.
func TestWalletTransfer_AfterTheOwnerChanged(t *testing.T) {
	w := api.New(t)
	from, to := w.NewOrg(), w.NewOrg()
	next := w.Join(from, "admin")
	wallet := w.Call("POST", "/wallets", api.Object{"name": "Main", "organization_id": from}).ID()
	offer := offerWallet(w, w.Owner, wallet, api.Object{"organization_id": to})
	accept(w, next, w.Call("POST", "/organizations/"+from+"/transfer", api.Object{"member_id": next.ID})).Is(http.StatusNoContent)
	accept(w, w.Owner, offer).Is(http.StatusNotFound)
	w.CallAs(next, "GET", "/wallets/"+wallet, nil).Is(http.StatusOK)
}

func TestWalletTransfer_NameTaken(t *testing.T) {
	w := api.New(t)
	org := w.NewOrg()
	mine := w.Call("POST", "/wallets", api.Object{"name": "Main"}).ID()
	w.Call("POST", "/wallets", api.Object{"name": "Main", "organization_id": org}).Is(http.StatusCreated)
	offer := offerWallet(w, w.Owner, mine, api.Object{"organization_id": org})
	accept(w, w.Owner, offer).Problem(http.StatusConflict, "org-wallet-name-taken")
	w.Call("PATCH", "/wallets/"+mine+"/settings", api.Object{"name": "Second"}).Is(http.StatusOK)
	accept(w, w.Owner, offer).Is(http.StatusNoContent)
}
