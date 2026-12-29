package groups_test

import (
	"net/http"
	"testing"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

type list[T any] struct{ Items []T }

func TestGroupsOfAnOrganization(t *testing.T) {
	w := api.New(t)
	org := w.Call("POST", "/organizations", api.Object{"name": "Events"}).ID()
	admin, member := w.Joined("/organizations/"+org, "admin"), w.Joined("/organizations/"+org, "member")

	uenf := w.CallAs(admin, "POST", "/namespaces", api.Object{"name": "UENF", "organization_id": org, "external_id": "1"}).ID()
	ufrj := w.CallAs(admin, "POST", "/namespaces", api.Object{"name": "UFRJ", "organization_id": org, "external_id": "2"}).ID()
	w.CallAs(admin, "POST", "/namespaces", api.Object{"name": "Again", "organization_id": org, "external_id": "1"}).Problem(http.StatusConflict, "external-id-taken")
	w.CallAs(member, "POST", "/namespaces", api.Object{"name": "Mine", "organization_id": org}).Is(http.StatusForbidden)
	w.CallAs(member, "GET", "/namespaces/"+uenf, nil).Is(http.StatusNotFound)

	var found list[models.Namespace]
	w.Call("GET", "/namespaces?external_id=2&organization_id="+org, nil).Into(http.StatusOK, &found)
	if len(found.Items) != 1 || found.Items[0].ID.String() != ufrj {
		t.Fatalf("found = %+v", found.Items)
	}

	// The same name twice, told apart by the app's own ID.
	secomp := w.CallAs(admin, "POST", "/namespaces/"+uenf+"/groups", api.Object{"name": "SECOMP", "external_id": "a"}).ID()
	w.CallAs(admin, "POST", "/namespaces/"+uenf+"/groups", api.Object{"name": "SECOMP", "external_id": "b"}).Is(http.StatusCreated)
	w.CallAs(admin, "POST", "/namespaces/"+uenf+"/groups", api.Object{"name": "SEENG", "external_id": "a"}).Problem(http.StatusConflict, "external-id-taken")
	w.CallAs(admin, "POST", "/namespaces/"+ufrj+"/groups", api.Object{"name": "SECOMP", "external_id": "a"}).Is(http.StatusCreated)

	w.CallAs(admin, "POST", "/forms", api.Object{"title": "Feedback", "group_id": secomp}).Is(http.StatusCreated)
	w.CallAs(admin, "POST", "/forms", api.Object{"title": "Feedback", "group_id": secomp}).Is(http.StatusCreated)
	w.CallAs(admin, "POST", "/forms", api.Object{"title": "Other", "namespace_id": uenf}).Is(http.StatusCreated)
	w.CallAs(admin, "POST", "/forms", api.Object{"title": "No", "group_id": secomp, "namespace_id": ufrj}).Problem(http.StatusBadRequest, "group-of-another-namespace")
	for path, want := range map[string]int{"/forms?group_id=" + secomp: 2, "/forms?namespace_id=" + uenf: 3, "/forms?namespace_id=" + ufrj: 0, "/forms": 0} {
		var forms list[models.Form]
		w.CallAs(admin, "GET", path, nil).Into(http.StatusOK, &forms)
		if len(forms.Items) != want {
			t.Errorf("%s has %d forms, want %d", path, len(forms.Items), want)
		}
	}

	var group models.Group
	w.CallAs(admin, "PATCH", "/groups/"+secomp, api.Object{"name": "SECOMP UENF"}).Into(http.StatusOK, &group)
	if group.Name != "SECOMP UENF" || group.ExternalID == nil || *group.ExternalID != "a" {
		t.Errorf("group = %+v, want the new name and the same external_id", group)
	}
	log := w.AuditLog(w.Owner, "/groups/"+secomp+"/audit-log")
	if e := api.Entry(t, log, models.AuditFormCreated); e.NamespaceID.String() != uenf || e.OrganizationID.String() != org {
		t.Errorf("created = %+v, want everything the form is in", e)
	}
	api.Entry(t, w.AuditLog(w.Owner, "/organizations/"+org+"/audit-log"), models.AuditGroupChanged)
}

func TestMoving(t *testing.T) {
	w := api.New(t)
	from := w.Call("POST", "/namespaces", api.Object{"name": "From"}).ID()
	to := w.Call("POST", "/namespaces", api.Object{"name": "To"}).ID()
	group := w.Call("POST", "/namespaces/"+from+"/groups", api.Object{"name": "SECOMP"}).ID()
	form := w.Call("POST", "/forms", api.Object{"title": "Feedback", "group_id": group}).ID()
	onlyFrom := w.Joined("/namespaces/"+from, "admin")
	inGroup := w.Joined("/groups/"+group, "admin")

	w.CallAs(onlyFrom, "POST", "/groups/"+group+"/move", api.Object{"namespace_id": to}).Is(http.StatusNotFound)
	w.CallAs(inGroup, "POST", "/groups/"+group+"/move", api.Object{"namespace_id": to}).Is(http.StatusNotFound)
	w.Call("POST", "/groups/"+group+"/move", api.Object{"namespace_id": to}).Is(http.StatusOK)
	w.CallAs(onlyFrom, "GET", "/forms/"+form+"/members", nil).Is(http.StatusNotFound)
	w.CallAs(inGroup, "GET", "/forms/"+form+"/members", nil).Is(http.StatusOK)

	// Someone's own form becomes the namespace's.
	mine := w.Call("POST", "/forms", api.Object{"title": "Mine"}).ID()
	friend := w.Joined("/forms/"+mine, "admin")
	w.Join("/namespaces/"+to, friend, "admin")
	w.CallAs(friend, "POST", "/forms/"+mine+"/move", api.Object{"namespace_id": to}).Is(http.StatusForbidden)
	w.Call("POST", "/forms/"+mine+"/move", api.Object{"namespace_id": to, "group_id": group}).Problem(http.StatusBadRequest, "move-needs-one-place")
	var moved models.Form
	w.Call("POST", "/forms/"+mine+"/move", api.Object{"group_id": group}).Into(http.StatusOK, &moved)
	if moved.OwnerID != nil || moved.NamespaceID.String() != to || moved.GroupID.String() != group {
		t.Errorf("moved = %+v", moved)
	}
	var people list[models.Member]
	w.Call("GET", "/forms/"+mine+"/members", nil).Into(http.StatusOK, &people)
	for _, m := range people.Items {
		if m.Role != models.RoleAdmin {
			t.Errorf("%s is still the form's %s", m.UserID, m.Role)
		}
	}
}
