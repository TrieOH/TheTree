package app

import (
	"net/http"
	"testing"
	"uuid"

	"payssage/models"
)

func (w *world) offerWallet(as uuid.UUID, wallet string, to object) answer {
	w.t.Helper()
	return w.callAs(as.String(), "POST", "/wallets/"+wallet+"/transfer", to)
}

func (w *world) accept(as uuid.UUID, a answer) answer {
	w.t.Helper()
	return w.callAs(as.String(), "POST", "/me/transfers/"+w.id(a)+"/accept", nil)
}

func TestWalletTransfer_IntoAnOrganizationAndOut(t *testing.T) {
	w := newWorld(t)
	org := w.newOrg() // of w.owner
	admin, person := w.join(org, "admin"), w.join(org, "member")
	s := w.newShop()
	key := w.newKey(s.wallet)
	_, err := w.pool.Exec(t.Context(), `UPDATE wallets SET owner_id = $1 WHERE id = $2`, person, s.wallet)
	if err != nil {
		t.Fatal(err)
	}

	// Only to a place the owner is in, and only by the owner.
	w.offerWallet(person, s.wallet, object{"organization_id": uuid.NewV7()}).is(http.StatusNotFound)
	w.offerWallet(person, s.wallet, object{"member_id": admin}).problem(http.StatusBadRequest, "validation")
	w.offerWallet(person, s.wallet, object{}).problem(http.StatusBadRequest, "validation")
	w.offerWallet(admin, s.wallet, object{"organization_id": org}).is(http.StatusForbidden)

	offer := w.offerWallet(person, s.wallet, object{"organization_id": org})
	w.offerWallet(person, s.wallet, object{"organization_id": org}).problem(http.StatusConflict, "transfer-pending")
	w.accept(person, offer).is(http.StatusNotFound) // a member can't answer for the organization
	w.callAs(admin.String(), "GET", "/wallets/"+s.wallet, nil).is(http.StatusForbidden)
	w.accept(admin, offer).is(http.StatusNoContent)

	var wallet models.Wallet
	w.callAs(admin.String(), "GET", "/wallets/"+s.wallet, nil).into(http.StatusOK, &wallet)
	if wallet.OwnerID != w.owner || wallet.OrganizationID == nil || wallet.OrganizationID.String() != org {
		t.Errorf("wallet = %+v, want it in the organization", wallet)
	}
	// The one who gave it is only a member there now, and the app didn't stop.
	w.callAs(person.String(), "GET", "/wallets/"+s.wallet+"/keys", nil).is(http.StatusForbidden)
	w.callKey(key.Key, "POST", "/wallets/"+s.wallet+"/intents", newCard(s.seller, "order-1", "card-1")).is(http.StatusCreated)
	w.jobs.run(t)
	if got := w.notifications(person, "?limit=1"); got.Items[0].Kind != models.NotificationTransferAccepted {
		t.Errorf("notifications = %+v, want that it was accepted", got.Items)
	}
	for who, wants := range map[uuid.UUID]bool{w.owner: true, admin: true, person: false} {
		told := false
		for _, n := range w.notifications(who, "").Items {
			told = told || n.Kind == models.NotificationReplaceKeys
		}
		if told != wants {
			t.Errorf("%s was told to replace the keys = %v, want %v", who, told, wants)
		}
	}

	// And back out, to a member.
	w.offerWallet(admin, s.wallet, object{"member_id": person}).is(http.StatusForbidden)
	w.offerWallet(w.owner, s.wallet, object{"member_id": uuid.NewV7()}).problem(http.StatusBadRequest, "not-org-member")
	out := w.offerWallet(w.owner, s.wallet, object{"member_id": person})
	w.accept(admin, out).is(http.StatusNotFound)
	w.accept(person, out).is(http.StatusNoContent)
	w.call("GET", "/wallets/"+s.wallet, nil).is(http.StatusForbidden)
	w.callAs(person.String(), "GET", "/wallets/"+s.wallet+"/keys", nil).is(http.StatusOK)
	entry(t, w.auditLog(w.owner, "/organizations/"+org+"/audit-log"), models.AuditWalletTransferred)
}

// An offer is only good while who made it still owns the wallet.
func TestWalletTransfer_AfterTheOwnerChanged(t *testing.T) {
	w := newWorld(t)
	from, to := w.newOrg(), w.newOrg()
	next := w.join(from, "admin")
	wallet := w.id(w.call("POST", "/wallets", object{"name": "Main", "organization_id": from}))
	offer := w.offerWallet(w.owner, wallet, object{"organization_id": to})
	w.accept(next, w.call("POST", "/organizations/"+from+"/transfer", object{"member_id": next})).is(http.StatusNoContent)
	w.accept(w.owner, offer).is(http.StatusNotFound)
	w.callAs(next.String(), "GET", "/wallets/"+wallet, nil).is(http.StatusOK)
}

func TestWalletTransfer_NameTaken(t *testing.T) {
	w := newWorld(t)
	org := w.newOrg()
	mine := w.id(w.call("POST", "/wallets", object{"name": "Main"}))
	w.call("POST", "/wallets", object{"name": "Main", "organization_id": org}).is(http.StatusCreated)
	offer := w.offerWallet(w.owner, mine, object{"organization_id": org})
	w.accept(w.owner, offer).problem(http.StatusConflict, "org-wallet-name-taken")
	w.call("PATCH", "/wallets/"+mine+"/settings", object{"name": "Second"}).is(http.StatusOK)
	w.accept(w.owner, offer).is(http.StatusNoContent)
}
