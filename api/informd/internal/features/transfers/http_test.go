package transfers_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func offers(w *api.API, who uuid.UUID) (ids []string) {
	w.T.Helper()
	var list struct{ Items []models.Transfer }
	w.CallAs(who, "GET", "/me/transfers", nil).Into(http.StatusOK, &list)
	for i := range list.Items {
		ids = append(ids, list.Items[i].ID.String())
	}
	return ids
}

func told(w *api.API, who uuid.UUID, kind models.NotificationKind) bool {
	w.T.Helper()
	w.Jobs.Work(w.T)
	var list models.NotificationList
	w.CallAs(who, "GET", "/me/notifications", nil).Into(http.StatusOK, &list)
	return slices.ContainsFunc(list.Items, func(n models.Notification) bool { return n.Kind == kind })
}

func role(w *api.API, place string, who uuid.UUID) (role models.Role) {
	w.T.Helper()
	var list struct{ Items []models.Member }
	w.CallAs(who, "GET", place+"/members", nil).Into(http.StatusOK, &list)
	for _, m := range list.Items {
		if m.UserID == who {
			role = m.Role
		}
	}
	return role
}

func TestHandingAnOrganizationOver(t *testing.T) {
	w := api.New(t)
	org := "/organizations/" + w.Call("POST", "/organizations", api.Object{"name": "Univents"}).ID()
	w.Key(org)
	ana, admin := uuid.NewV7(), w.Joined(org, models.RoleAdmin)
	offer := func(who uuid.UUID, to uuid.UUID) api.Answer {
		return w.CallAs(who, "POST", org+"/transfer", api.Object{"email": api.AddressOf(to)})
	}
	offer(admin, admin).Is(http.StatusForbidden)
	id := offer(w.Owner, ana).ID()
	offer(w.Owner, admin).Problem(http.StatusConflict, "transfer-pending")
	mail := w.Sent()
	if len(mail) != 1 || mail[0].To != api.AddressOf(ana) || !strings.Contains(mail[0].Data, "/transfers/"+id) || !told(w, ana, models.NotificationTransferOffered) {
		t.Errorf("mail = %+v", mail)
	}
	if len(offers(w, admin)) != 0 || len(offers(w, ana)) != 1 || len(offers(w, w.Owner)) != 1 {
		t.Error("the wrong people see the offer")
	}
	accept := "/me/transfers/" + id + "/accept"
	w.CallAs(admin, "POST", accept, nil).Is(http.StatusNotFound)
	w.CallAs(ana, "POST", accept, nil).Is(http.StatusNoContent)
	w.CallAs(ana, "POST", accept, nil).Is(http.StatusNotFound)
	if got := role(w, org, ana); got != models.RoleOwner {
		t.Errorf("the new owner is %q", got)
	}
	if got := role(w, org, w.Owner); got != models.RoleAdmin {
		t.Errorf("the old owner is %q", got)
	}
	if !told(w, ana, models.NotificationReplaceKeys) || !told(w, w.Owner, models.NotificationTransferAccepted) {
		t.Error("they weren't told")
	}
	api.Entry(t, w.AuditLog(ana, org+"/audit-log"), models.AuditTransferAccepted)
}

func TestHandingANamespaceOver(t *testing.T) {
	w := api.New(t)
	ana := uuid.NewV7()
	namespace := "/namespaces/" + w.Call("POST", "/namespaces", api.Object{"name": "UENF"}).ID()
	org := w.CallAs(ana, "POST", "/organizations", api.Object{"name": "Univents"}).ID()
	w.Call("POST", namespace+"/transfer", api.Object{}).Problem(http.StatusBadRequest, "validation")
	w.Call("POST", namespace+"/transfer", api.Object{"organization_id": org, "email": api.AddressOf(ana)}).Problem(http.StatusBadRequest, "validation")
	w.Call("POST", namespace+"/transfer", api.Object{"organization_id": uuid.NewV7()}).Is(http.StatusNotFound)
	id := w.Call("POST", namespace+"/transfer", api.Object{"organization_id": org}).ID()
	if !told(w, ana, models.NotificationTransferOffered) || len(offers(w, ana)) != 1 {
		t.Error("the organization's owner doesn't hear of it")
	}
	w.CallAs(ana, "POST", "/me/transfers/"+id+"/accept", nil).Is(http.StatusNoContent)
	var moved models.Namespace
	w.CallAs(ana, "GET", namespace, nil).Into(http.StatusOK, &moved)
	if moved.OwnerID != nil || moved.OrganizationID == nil || moved.OrganizationID.String() != org || role(w, namespace, w.Owner) != models.RoleAdmin {
		t.Errorf("namespace = %+v", moved)
	}

	// And back to a person.
	w.Call("POST", namespace+"/transfer", api.Object{"email": api.AddressOf(w.Owner)}).Is(http.StatusForbidden)
	id = w.CallAs(ana, "POST", namespace+"/transfer", api.Object{"email": api.AddressOf(w.Owner)}).ID()
	w.Call("POST", "/me/transfers/"+id+"/accept", nil).Is(http.StatusNoContent)
	if role(w, namespace, w.Owner) != models.RoleOwner {
		t.Error("the new owner isn't one")
	}
	w.CallAs(ana, "GET", namespace, nil).Is(http.StatusNotFound)
}

func TestHandingFormsAndGroupsOver(t *testing.T) {
	w := api.New(t)
	ana := uuid.NewV7()
	theirs := "/namespaces/" + w.CallAs(ana, "POST", "/namespaces", api.Object{"name": "UFRJ"}).ID()
	namespace := "/namespaces/" + w.Call("POST", "/namespaces", api.Object{"name": "UENF"}).ID()
	group := "/groups/" + w.Call("POST", namespace+"/groups", api.Object{"name": "SECOMP"}).ID()
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Sign-up", "group_id": group[len("/groups/"):]}).ID()

	id := w.Call("POST", group+"/transfer", api.Object{"namespace_id": theirs[len("/namespaces/"):]}).ID()
	w.CallAs(ana, "POST", "/me/transfers/"+id+"/accept", nil).Is(http.StatusNoContent)
	w.CallAs(ana, "GET", form, nil).Is(http.StatusOK)
	w.Call("GET", form, nil).Is(http.StatusNotFound)

	// A form of a namespace can't go to a person, and one's own can.
	w.CallAs(ana, "POST", form+"/transfer", api.Object{"email": api.AddressOf(w.Owner)}).Problem(http.StatusConflict, "form-of-namespace")
	own := w.Form(api.Object{"key": "name"})
	id = w.Call("POST", own+"/transfer", api.Object{"email": api.AddressOf(ana)}).ID()
	w.CallAs(ana, "POST", "/me/transfers/"+id+"/accept", nil).Is(http.StatusNoContent)
	if role(w, own, ana) != models.RoleOwner || role(w, own, w.Owner) != models.RoleAdmin {
		t.Error("the form's owner is wrong")
	}
	id = w.CallAs(ana, "POST", own+"/transfer", api.Object{"namespace_id": namespace[len("/namespaces/"):]}).ID()
	w.Call("POST", "/me/transfers/"+id+"/accept", nil).Is(http.StatusNoContent)
	var moved models.Form
	w.Call("GET", own, nil).Into(http.StatusOK, &moved)
	if moved.OwnerID != nil || "/namespaces/"+moved.NamespaceID.String() != namespace || role(w, own, ana) != models.RoleAdmin {
		t.Errorf("form = %+v", moved)
	}
}

func TestOffersThatEnd(t *testing.T) {
	w := api.New(t)
	form, ana, bia := w.Form(api.Object{"key": "name"}), uuid.NewV7(), uuid.NewV7()
	offer := func(who, to uuid.UUID) string {
		return "/me/transfers/" + w.CallAs(who, "POST", form+"/transfer", api.Object{"email": api.AddressOf(to)}).ID()
	}
	first := offer(w.Owner, ana)
	w.CallAs(bia, "DELETE", first, nil).Is(http.StatusNotFound)
	w.CallAs(ana, "DELETE", first, nil).Is(http.StatusNoContent)
	w.CallAs(ana, "POST", first+"/accept", nil).Is(http.StatusNotFound)
	second := offer(w.Owner, ana)
	w.Call("DELETE", second, nil).Is(http.StatusNoContent)
	w.CallAs(ana, "POST", second+"/accept", nil).Is(http.StatusNotFound)

	// An address nobody checked could be anybody's.
	third := offer(w.Owner, w.Unverified)
	w.CallAs(w.Unverified, "POST", third+"/accept", nil).Is(http.StatusNotFound)
	_, err := w.Pool.Exec(t.Context(), `UPDATE transfers SET expires_at = now() - interval '1 minute' WHERE status = 'pending'`)
	if err != nil {
		t.Fatal(err)
	}

	// Whoever offered it doesn't own it any more.
	fourth := offer(w.Owner, ana)
	_, err = w.Pool.Exec(t.Context(), `UPDATE members SET role = 'admin' WHERE user_id = $1`, w.Owner)
	if err != nil {
		t.Fatal(err)
	}
	w.CallAs(ana, "POST", fourth+"/accept", nil).Is(http.StatusNotFound)
}
