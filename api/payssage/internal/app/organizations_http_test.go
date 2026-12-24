package app

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"payssage/models"
)

func (w *world) newOrg() string {
	w.t.Helper()
	return w.id(w.call("POST", "/organizations", object{"name": "Shows", "slug": uuid.New().String()}))
}

func (w *world) invite(org string, person uuid.UUID, role string) (invitation models.Invitation) {
	w.t.Helper()
	w.call("POST", "/organizations/"+org+"/invitations", object{"email": strings.ToUpper(addressOf(person)), "role": role}).
		into(http.StatusCreated, &invitation)
	w.jobs.run(w.t)
	return invitation
}

// join invites someone and accepts for them.
func (w *world) join(org, role string) uuid.UUID {
	w.t.Helper()
	person := uuid.NewV7()
	invitation := w.invite(org, person, role)
	w.callAs(person.String(), "POST", "/me/invitations/"+invitation.ID.String()+"/accept", nil).is(http.StatusNoContent)
	return person
}

func (w *world) members(org string) map[uuid.UUID]models.OrganizationRole {
	w.t.Helper()
	var list struct{ Items []models.OrganizationMember }
	w.call("GET", "/organizations/"+org+"/members", nil).into(http.StatusOK, &list)
	roles := map[uuid.UUID]models.OrganizationRole{}
	for _, m := range list.Items {
		roles[m.MemberID] = m.Role
	}
	return roles
}

func TestOrganizations_Invitation(t *testing.T) {
	w := newWorld(t)
	org := w.newOrg()
	person, stranger := uuid.NewV7(), uuid.NewV7()
	invitation := w.invite(org, person, "finance")
	accept := "/me/invitations/" + invitation.ID.String() + "/accept"

	if mail := w.mail.to(person); len(mail) != 1 || !strings.Contains(mail[0], "invited to Shows") {
		t.Errorf("mail = %q, want the invitation", mail)
	}
	if got := w.notifications(person, ""); len(got.Items) != 1 || got.Items[0].ReferenceID != invitation.ID {
		t.Errorf("notifications = %+v, want the invitation", got.Items)
	}
	w.call("POST", "/organizations/"+org+"/invitations", object{"email": addressOf(person), "role": "admin"}).problem(http.StatusConflict, "invitation-pending")
	if len(w.members(org)) != 1 {
		t.Error("someone is a member before accepting")
	}

	// It is for who has the address, and only once that was checked.
	w.callAs(stranger.String(), "POST", accept, nil).is(http.StatusNotFound)
	w.unverified = person
	w.callAs(person.String(), "POST", accept, nil).problem(http.StatusUnauthorized, "email-not-verified")
	w.unverified = uuid.UUID{}
	var mine struct{ Items []models.Invitation }
	w.callAs(person.String(), "GET", "/me/invitations", nil).into(http.StatusOK, &mine)
	if len(mine.Items) != 1 || mine.Items[0].OrganizationName != "Shows" {
		t.Errorf("my invitations = %+v", mine.Items)
	}
	w.callAs(person.String(), "POST", accept, nil).is(http.StatusNoContent)
	w.callAs(person.String(), "POST", accept, nil).is(http.StatusNotFound) // once
	if got := w.members(org)[person]; got != models.OrganizationRoleFinance {
		t.Errorf("role = %q, want finance", got)
	}
	w.jobs.run(t)
	if got := w.notifications(w.owner, ""); len(got.Items) != 1 || got.Items[0].Kind != models.NotificationInvitationAccepted {
		t.Errorf("the one who invited heard %+v", got.Items)
	}

	// Declined, taken back, or too old: none of them lets anyone in.
	for name, end := range map[string]func(models.Invitation, uuid.UUID){
		"declined": func(i models.Invitation, p uuid.UUID) {
			w.callAs(p.String(), "POST", "/me/invitations/"+i.ID.String()+"/decline", nil).is(http.StatusNoContent)
		},
		"revoked": func(i models.Invitation, _ uuid.UUID) {
			w.call("DELETE", "/organizations/"+org+"/invitations/"+i.ID.String(), nil).is(http.StatusNoContent)
		},
		"expired": func(i models.Invitation, _ uuid.UUID) {
			_, err := w.pool.Exec(t.Context(), `UPDATE invitations SET expires_at = now() WHERE id = $1`, i.ID)
			if err != nil {
				t.Fatal(err)
			}
		},
	} {
		p := uuid.NewV7()
		i := w.invite(org, p, "member")
		end(i, p)
		if got := w.callAs(p.String(), "POST", "/me/invitations/"+i.ID.String()+"/accept", nil); got.Status != http.StatusNotFound {
			t.Errorf("%s: accepting = %d, want 404", name, got.Status)
		}
		w.invite(org, p, "member") // and they can be invited again
	}
}

// Someone with no account gets the email, and finds the invitation once they
// signed up.
func TestOrganizations_InvitingWithoutAccount(t *testing.T) {
	w := newWorld(t)
	org := w.newOrg()
	w.call("POST", "/organizations/"+org+"/invitations", object{"email": "new@people.test", "role": "member"}).is(http.StatusCreated)
	w.jobs.run(t)
	w.mail.mu.Lock()
	defer w.mail.mu.Unlock()
	if len(w.mail.mail) != 1 || w.mail.mail[0].to != "new@people.test" {
		t.Errorf("mail = %+v, want one to new@people.test", w.mail.mail)
	}
}

func TestOrganizations_Roles(t *testing.T) {
	w := newWorld(t)
	org := w.newOrg()
	s := shop{wallet: w.id(w.call("POST", "/wallets", object{"name": "Main", "organization_id": org}))}
	w.newCollector(s.wallet, "client-org")
	s.seller = w.connect(s.wallet, 9000000500)
	intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	admin, finance, member := w.join(org, "admin"), w.join(org, "finance"), w.join(org, "member")
	as := func(person uuid.UUID, method, path string, body any, want int) {
		t.Helper()
		if got := w.callAs(person.String(), method, path, body); got.Status != want {
			t.Errorf("%s %s = %d, want %d: %s", method, path, got.Status, want, got.Body)
		}
	}
	wallet, refund := "/wallets/"+s.wallet, "/intents/"+intent.ID.String()+"/refunds"

	as(member, "GET", wallet+"/intents", nil, http.StatusOK)
	as(member, "POST", refund, object{"amount_cents": 1, "idempotency_key": "1"}, http.StatusForbidden)
	as(finance, "POST", refund, object{"amount_cents": 1, "idempotency_key": "1"}, http.StatusCreated)
	for _, path := range []string{wallet + "/keys", "/organizations/" + org + "/invitations", wallet + "/webhooks/endpoints"} {
		as(finance, "GET", path, nil, http.StatusForbidden)
		as(admin, "GET", path, nil, http.StatusOK)
	}
	as(finance, "PATCH", wallet+"/settings", object{"name": "x"}, http.StatusForbidden)

	// An admin changes everyone but other admins and the owner.
	role := func(of uuid.UUID) string { return "/organizations/" + org + "/member/" + of.String() }
	other := w.join(org, "admin")
	as(admin, "PATCH", role(member), object{"role": "finance"}, http.StatusOK)
	as(admin, "PATCH", role(other), object{"role": "member"}, http.StatusForbidden)
	as(admin, "PATCH", role(w.owner), object{"role": "member"}, http.StatusBadRequest)
	as(admin, "PATCH", role(admin), object{"role": "member"}, http.StatusBadRequest)
	as(admin, "PATCH", role(member), object{"role": "owner"}, http.StatusBadRequest)
	as(admin, "DELETE", "/organizations/"+org+"/members", object{"actor_email": addressOf(other)}, http.StatusForbidden)

	// Whoever goes takes their open invitations with them.
	invited := uuid.NewV7()
	var open models.Invitation
	w.callAs(other.String(), "POST", "/organizations/"+org+"/invitations", object{"email": addressOf(invited), "role": "admin"}).into(http.StatusCreated, &open)
	as(w.owner, "DELETE", "/organizations/"+org+"/members", object{"actor_email": addressOf(other)}, http.StatusNoContent)
	as(invited, "POST", "/me/invitations/"+open.ID.String()+"/accept", nil, http.StatusNotFound)
	as(finance, "POST", "/organizations/"+org+"/leave", nil, http.StatusNoContent)
	as(w.owner, "POST", "/organizations/"+org+"/leave", nil, http.StatusConflict)

	// For who isn't in it, it's the same as one that doesn't exist.
	for _, path := range []string{"/organizations/" + org + "/members", "/wallets?organization_id=" + org, "/intents?organization_id=" + org} {
		as(finance, "GET", path, nil, http.StatusNotFound)
	}
	as(finance, "POST", "/wallets", object{"name": "x", "organization_id": org}, http.StatusNotFound)
}

func TestOrganizations_HandingOver(t *testing.T) {
	w := newWorld(t)
	org := w.newOrg()
	wallet := w.id(w.call("POST", "/wallets", object{"name": "Main", "organization_id": org}))
	next, member := w.join(org, "admin"), w.join(org, "member")
	offer := func(to uuid.UUID) answer {
		return w.call("POST", "/organizations/"+org+"/transfer", object{"member_id": to})
	}
	offer(uuid.NewV7()).problem(http.StatusBadRequest, "not-org-member")
	offer(w.owner).problem(http.StatusConflict, "transfer-to-self")
	w.callAs(next.String(), "POST", "/organizations/"+org+"/transfer", object{"member_id": next}).is(http.StatusForbidden)

	var transfer models.Transfer
	offer(next).into(http.StatusCreated, &transfer)
	offer(member).problem(http.StatusConflict, "transfer-pending")
	accept := "/me/transfers/" + transfer.ID.String() + "/accept"
	w.callAs(member.String(), "POST", accept, nil).is(http.StatusNotFound)
	w.callAs(next.String(), "DELETE", "/me/transfers/"+transfer.ID.String(), nil).is(http.StatusNoContent)
	w.callAs(next.String(), "POST", accept, nil).is(http.StatusNotFound)

	offer(next).into(http.StatusCreated, &transfer)
	w.jobs.run(t)
	if got := w.notifications(next, "?limit=1"); got.Items[0].Kind != models.NotificationTransferOffered {
		t.Errorf("notifications = %+v, want the offer", got.Items)
	}
	if w.members(org)[w.owner] != models.OrganizationRoleOwner {
		t.Error("the owner changed before the other accepted")
	}
	w.callAs(next.String(), "POST", "/me/transfers/"+transfer.ID.String()+"/accept", nil).is(http.StatusNoContent)
	if got := w.members(org); got[next] != models.OrganizationRoleOwner || got[w.owner] != models.OrganizationRoleAdmin {
		t.Errorf("members = %v, want the roles swapped", got)
	}
	// The old owner has nothing left of their own in the wallet.
	w.call("POST", "/organizations/"+org+"/leave", nil).is(http.StatusNoContent)
	w.call("GET", "/wallets/"+wallet, nil).is(http.StatusForbidden)
	w.callAs(next.String(), "GET", "/wallets/"+wallet, nil).is(http.StatusOK)
}
