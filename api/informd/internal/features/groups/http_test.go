package groups_test

import (
	"net/http"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

type list[T any] struct{ Items []T }

func TestGroupsOfAnOrganization(t *testing.T) {
	w := api.New(t)
	org := w.Call("POST", "/organizations", api.Object{"name": "Events"}).ID()
	admin, member := uuid.NewV7(), uuid.NewV7()
	w.Join(org, admin, "admin")
	w.Join(org, member, "member")

	uenf := w.CallAs(admin, "POST", "/namespaces", api.Object{"name": "UENF", "organization_id": org, "external_id": "1"}).ID()
	ufrj := w.CallAs(admin, "POST", "/namespaces", api.Object{"name": "UFRJ", "organization_id": org, "external_id": "2"}).ID()
	w.CallAs(admin, "POST", "/namespaces", api.Object{"name": "Again", "organization_id": org, "external_id": "1"}).Problem(http.StatusConflict, "external-id-taken")
	w.CallAs(member, "POST", "/namespaces", api.Object{"name": "Mine", "organization_id": org}).Is(http.StatusForbidden)
	w.CallAs(member, "GET", "/namespaces/"+uenf, nil).Is(http.StatusForbidden)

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
