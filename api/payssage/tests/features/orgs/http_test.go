package orgs_test

import (
	"net/http"
	"testing"
	"uuid"

	"payssage/internal/testsetup/api"
	"payssage/models"

	"github.com/TrieOH/TheTree/sdk/go/IdentityX/idxtest"
)

func members(w *api.API, org string) map[uuid.UUID]models.OrganizationRole {
	w.T.Helper()
	var list struct{ Items []models.OrganizationMember }
	w.Call("GET", "/organizations/"+org+"/members", nil).Into(http.StatusOK, &list)
	roles := map[uuid.UUID]models.OrganizationRole{}
	for _, m := range list.Items {
		roles[m.MemberID] = m.Role
	}
	return roles
}

func TestOrganizations_Invitation(t *testing.T) {
	w := api.New(t)
	org := w.NewOrg()
	person, stranger := w.Person(), w.Person()
	invitation := w.Invite(org, person, "finance")
	accept := "/me/invitations/" + invitation.ID.String() + "/accept"

	if mail := w.Mail.To(t, person.Email); len(mail) != 1 || !mail[0].Contains("invited to Shows") {
		t.Errorf("mail = %+v, want the invitation", mail)
	}
	if got := w.Notifications(person, ""); len(got.Items) != 1 || got.Items[0].ReferenceID != invitation.ID {
		t.Errorf("notifications = %+v, want the invitation", got.Items)
	}
	w.Call("POST", "/organizations/"+org+"/invitations", api.Object{"email": person.Email, "role": "admin"}).Problem(http.StatusConflict, "invitation-pending")
	if len(members(w, org)) != 1 {
		t.Error("someone is a member before accepting")
	}

	// It is for who has the address, and only once that was checked.
	w.CallAs(stranger, "POST", accept, nil).Is(http.StatusNotFound)
	person.Unverify()
	w.CallAs(person, "POST", accept, nil).Problem(http.StatusUnauthorized, "email-not-verified")
	person.Verify()
	var mine struct{ Items []models.Invitation }
	w.CallAs(person, "GET", "/me/invitations", nil).Into(http.StatusOK, &mine)
	if len(mine.Items) != 1 || mine.Items[0].OrganizationName != "Shows" {
		t.Errorf("my invitations = %+v", mine.Items)
	}
	w.CallAs(person, "POST", accept, nil).Is(http.StatusNoContent)
	w.CallAs(person, "POST", accept, nil).Is(http.StatusNotFound) // once
	if got := members(w, org)[person.ID]; got != models.OrganizationRoleFinance {
		t.Errorf("role = %q, want finance", got)
	}
	w.Jobs.Work(t)
	if got := w.Notifications(w.Owner, ""); len(got.Items) != 1 || got.Items[0].Kind != models.NotificationInvitationAccepted {
		t.Errorf("the one who invited heard %+v", got.Items)
	}

	// Declined, taken back, or too old: none of them lets anyone in.
	for name, end := range map[string]func(models.Invitation, *idxtest.Person){
		"declined": func(i models.Invitation, p *idxtest.Person) {
			w.CallAs(p, "POST", "/me/invitations/"+i.ID.String()+"/decline", nil).Is(http.StatusNoContent)
		},
		"revoked": func(i models.Invitation, _ *idxtest.Person) {
			w.Call("DELETE", "/organizations/"+org+"/invitations/"+i.ID.String(), nil).Is(http.StatusNoContent)
		},
		"expired": func(i models.Invitation, _ *idxtest.Person) {
			_, err := w.DB.Pool.Exec(t.Context(), `UPDATE invitations SET expires_at = now() WHERE id = $1`, i.ID)
			if err != nil {
				t.Fatal(err)
			}
		},
	} {
		p := w.Person()
		i := w.Invite(org, p, "member")
		end(i, p)
		if got := w.CallAs(p, "POST", "/me/invitations/"+i.ID.String()+"/accept", nil); got.Status != http.StatusNotFound {
			t.Errorf("%s: accepting = %d, want 404", name, got.Status)
		}
		w.Invite(org, p, "member") // and they can be invited again
	}
}

// Someone with no account gets the email, and finds the invitation once they
// signed up.
func TestOrganizations_InvitingWithoutAccount(t *testing.T) {
	w := api.New(t)
	org := w.NewOrg()
	w.Call("POST", "/organizations/"+org+"/invitations", api.Object{"email": "new@people.test", "role": "member"}).Is(http.StatusCreated)
	w.Jobs.Work(t)
	if mail := w.Mail.All(t); len(mail) != 1 || !mail[0].IsTo("new@people.test") {
		t.Errorf("mail = %+v, want one to new@people.test", mail)
	}
}

func TestOrganizations_Roles(t *testing.T) {
	w := api.New(t)
	org := w.NewOrg()
	s := api.Shop{Wallet: w.Call("POST", "/wallets", api.Object{"name": "Main", "organization_id": org}).ID()}
	w.NewCollector(s.Wallet, "client-org")
	s.Seller = w.Connect(s.Wallet, 9000000500)
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	admin, finance, member := w.Join(org, "admin"), w.Join(org, "finance"), w.Join(org, "member")
	as := func(person *idxtest.Person, method, path string, body any, want int) {
		t.Helper()
		if got := w.CallAs(person, method, path, body); got.Status != want {
			t.Errorf("%s %s = %d, want %d: %s", method, path, got.Status, want, got.Body)
		}
	}
	wallet, refund := "/wallets/"+s.Wallet, "/intents/"+intent.ID.String()+"/refunds"

	as(member, "GET", wallet+"/intents", nil, http.StatusOK)
	as(member, "POST", refund, api.Object{"amount_cents": 1, "idempotency_key": "1"}, http.StatusForbidden)
	as(finance, "POST", refund, api.Object{"amount_cents": 1, "idempotency_key": "1"}, http.StatusCreated)
	for _, path := range []string{wallet + "/keys", "/organizations/" + org + "/invitations", wallet + "/webhooks/endpoints"} {
		as(finance, "GET", path, nil, http.StatusForbidden)
		as(admin, "GET", path, nil, http.StatusOK)
	}
	as(finance, "PATCH", wallet+"/settings", api.Object{"name": "x"}, http.StatusForbidden)

	// An admin changes everyone but other admins and the owner.
	role := func(of *idxtest.Person) string { return "/organizations/" + org + "/member/" + of.ID.String() }
	other := w.Join(org, "admin")
	as(admin, "PATCH", role(member), api.Object{"role": "finance"}, http.StatusOK)
	as(admin, "PATCH", role(other), api.Object{"role": "member"}, http.StatusForbidden)
	as(admin, "PATCH", role(w.Owner), api.Object{"role": "member"}, http.StatusBadRequest)
	as(admin, "PATCH", role(admin), api.Object{"role": "member"}, http.StatusBadRequest)
	as(admin, "PATCH", role(member), api.Object{"role": "owner"}, http.StatusBadRequest)
	as(admin, "DELETE", "/organizations/"+org+"/members", api.Object{"actor_email": other.Email}, http.StatusForbidden)

	// Whoever goes takes their open invitations with them.
	invited := w.Person()
	var open models.Invitation
	w.CallAs(other, "POST", "/organizations/"+org+"/invitations", api.Object{"email": invited.Email, "role": "admin"}).Into(http.StatusCreated, &open)
	as(w.Owner, "DELETE", "/organizations/"+org+"/members", api.Object{"actor_email": other.Email}, http.StatusNoContent)
	as(invited, "POST", "/me/invitations/"+open.ID.String()+"/accept", nil, http.StatusNotFound)
	as(finance, "POST", "/organizations/"+org+"/leave", nil, http.StatusNoContent)
	as(w.Owner, "POST", "/organizations/"+org+"/leave", nil, http.StatusConflict)

	// For who isn't in it, it's the same as one that doesn't exist.
	for _, path := range []string{"/organizations/" + org + "/members", "/wallets?organization_id=" + org, "/intents?organization_id=" + org} {
		as(finance, "GET", path, nil, http.StatusNotFound)
	}
	as(finance, "POST", "/wallets", api.Object{"name": "x", "organization_id": org}, http.StatusNotFound)
}

func TestOrganizations_HandingOver(t *testing.T) {
	w := api.New(t)
	org := w.NewOrg()
	wallet := w.Call("POST", "/wallets", api.Object{"name": "Main", "organization_id": org}).ID()
	next, member := w.Join(org, "admin"), w.Join(org, "member")
	offer := func(to *idxtest.Person) api.Answer {
		return w.Call("POST", "/organizations/"+org+"/transfer", api.Object{"member_id": to.ID})
	}
	offer(w.Person()).Problem(http.StatusBadRequest, "not-org-member")
	offer(w.Owner).Problem(http.StatusConflict, "transfer-to-self")
	w.CallAs(next, "POST", "/organizations/"+org+"/transfer", api.Object{"member_id": next.ID}).Is(http.StatusForbidden)

	var transfer models.Transfer
	offer(next).Into(http.StatusCreated, &transfer)
	offer(member).Problem(http.StatusConflict, "transfer-pending")
	accept := "/me/transfers/" + transfer.ID.String() + "/accept"
	w.CallAs(member, "POST", accept, nil).Is(http.StatusNotFound)
	w.CallAs(next, "DELETE", "/me/transfers/"+transfer.ID.String(), nil).Is(http.StatusNoContent)
	w.CallAs(next, "POST", accept, nil).Is(http.StatusNotFound)

	offer(next).Into(http.StatusCreated, &transfer)
	w.Jobs.Work(t)
	if got := w.Notifications(next, "?limit=1"); got.Items[0].Kind != models.NotificationTransferOffered {
		t.Errorf("notifications = %+v, want the offer", got.Items)
	}
	if members(w, org)[w.Owner.ID] != models.OrganizationRoleOwner {
		t.Error("the owner changed before the other accepted")
	}
	w.CallAs(next, "POST", "/me/transfers/"+transfer.ID.String()+"/accept", nil).Is(http.StatusNoContent)
	if got := members(w, org); got[next.ID] != models.OrganizationRoleOwner || got[w.Owner.ID] != models.OrganizationRoleAdmin {
		t.Errorf("members = %v, want the roles swapped", got)
	}
	// The old owner has nothing left of their own in the wallet.
	w.Call("POST", "/organizations/"+org+"/leave", nil).Is(http.StatusNoContent)
	w.Call("GET", "/wallets/"+wallet, nil).Is(http.StatusForbidden)
	w.CallAs(next, "GET", "/wallets/"+wallet, nil).Is(http.StatusOK)
}
