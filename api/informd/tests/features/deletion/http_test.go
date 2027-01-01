package deletion_test

import (
	"net/http"
	"testing"
	"time"

	"Informd/internal/testsetup/api"
	"Informd/models"

	"github.com/TrieOH/TheTree/sdk/go/IdentityX/idxtest"
)

// tree is an organization with a namespace, a group and a form that is open.
type tree struct{ org, namespace, group, form string }

func grow(w *api.API) (t tree) {
	w.T.Helper()
	org := w.Call("POST", "/organizations", api.Object{"name": "Univents"}).ID()
	namespace := w.Call("POST", "/namespaces", api.Object{"name": "UENF", "organization_id": org}).ID()
	group := w.Call("POST", "/namespaces/"+namespace+"/groups", api.Object{"name": "SECOMP"}).ID()
	return tree{"/organizations/" + org, "/namespaces/" + namespace, "/groups/" + group, formIn(w, group)}
}

func formIn(w *api.API, group string) string {
	w.T.Helper()
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Sign-up", "group_id": group}).ID()
	w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "name"})})
	return form
}

func deletedAgo(w *api.API, days int) {
	w.T.Helper()
	for _, table := range []string{"organizations", "namespaces", "groups", "forms"} {
		_, err := w.DB.Pool.Exec(w.T.Context(), `UPDATE `+table+` SET deleted_at = $1 WHERE deleted_at IS NOT NULL`, time.Now().AddDate(0, 0, -days))
		if err != nil {
			w.T.Fatal(err)
		}
	}
}

func rows(w *api.API, table string) (n int) {
	w.T.Helper()
	err := w.DB.Pool.QueryRow(w.T.Context(), `SELECT count(*) FROM `+table).Scan(&n)
	if err != nil {
		w.T.Fatal(err)
	}
	return n
}

func deleted(w *api.API, who *idxtest.Person) []models.DeletedThing {
	w.T.Helper()
	var list struct{ Items []models.DeletedThing }
	w.CallAs(who, "GET", "/me/deleted", nil).Into(http.StatusOK, &list)
	return list.Items
}

func TestDeletingAForm(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	admin := w.Joined(form, models.RoleAdmin)
	answers := api.Object{"answers": api.Object{}}
	response := w.Anyone("POST", form+"/responses", answers).ID()

	var preview models.Deletion
	w.Call("GET", form+"/deletion", nil).Into(http.StatusOK, &preview)
	if preview.Forms != 1 || preview.Responses != 1 || time.Until(preview.ErasedAt) < 29*24*time.Hour {
		t.Errorf("preview = %+v", preview)
	}
	w.CallAs(admin, "POST", form+"/deletion", nil).Is(http.StatusForbidden)
	w.CallAs(w.Person(), "POST", form+"/deletion", nil).Is(http.StatusNotFound)
	w.Call("DELETE", form+"/deletion", nil).Is(http.StatusNotFound)
	w.Call("POST", form+"/deletion", nil).Is(http.StatusNoContent)
	w.Call("POST", form+"/deletion", nil).Problem(http.StatusConflict, "deleted")

	// Off, for whoever answers and for its people.
	w.Anyone("POST", form+"/responses", answers).Is(http.StatusNotFound)
	w.Anyone("GET", form+"/answerable", nil).Is(http.StatusNotFound)
	w.Anyone("POST", form+"/reports", api.Object{"reason": "spam"}).Is(http.StatusNotFound)
	w.CallAs(admin, "GET", form+"/responses", nil).Problem(http.StatusConflict, "deleted")
	var forms struct{ Items []models.Form }
	w.Call("GET", "/forms", nil).Into(http.StatusOK, &forms)
	if len(forms.Items) != 0 || len(deleted(w, admin)) != 0 || len(deleted(w, w.Owner)) != 1 {
		t.Errorf("forms = %+v", forms.Items)
	}

	w.Call("DELETE", form+"/deletion", nil).Is(http.StatusNoContent)
	w.Call("GET", form+"/responses/"+response, nil).Is(http.StatusOK)
	w.Anyone("POST", form+"/responses", answers).Is(http.StatusCreated)
}

func TestDeletingAnOrganization(t *testing.T) {
	w := api.New(t)
	p := grow(w)
	key := w.Key(p.group).Key
	other := formIn(w, p.group[len("/groups/"):])
	w.Call("POST", other+"/deletion", nil).Is(http.StatusNoContent)

	w.CallAs(w.Joined(p.org, models.RoleAdmin), "POST", p.org+"/deletion", nil).Is(http.StatusForbidden)
	w.Call("POST", p.org+"/deletion", nil).Is(http.StatusNoContent)
	for _, path := range []string{p.org, p.namespace, p.group, p.form} {
		w.Call("GET", path, nil).Problem(http.StatusConflict, "deleted")
	}
	w.Anyone("GET", p.form+"/answerable", nil).Is(http.StatusNotFound)
	w.CallKey(key, "GET", p.group, nil).Problem(http.StatusUnauthorized, "invalid-app-key")
	if got := deleted(w, w.Owner); len(got) != 1 || got[0].Kind != "organization" {
		t.Errorf("deleted = %+v, want only the organization", got)
	}

	// What is inside comes back with it, but not what was deleted before.
	w.Call("DELETE", p.form+"/deletion", nil).Problem(http.StatusConflict, "restore-outside")
	w.Call("DELETE", p.org+"/deletion", nil).Is(http.StatusNoContent)
	w.CallKey(key, "GET", p.form, nil).Is(http.StatusOK)
	w.Anyone("GET", p.form+"/answerable", nil).Is(http.StatusOK)
	w.Call("GET", other, nil).Problem(http.StatusConflict, "deleted")
	w.CallKey(key, "GET", other, nil).Is(http.StatusNotFound)
	w.Call("DELETE", other+"/deletion", nil).Is(http.StatusNoContent)
}

func TestErasedAfter30Days(t *testing.T) {
	w := api.New(t)
	gone, stays := grow(w), grow(w)
	for _, form := range []string{gone.form, stays.form} {
		w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}).Is(http.StatusCreated)
	}
	w.Call("POST", gone.org+"/deletion", nil).Is(http.StatusNoContent)
	w.Jobs.Work(t)
	if mail := w.Sent(); len(mail) != 1 {
		t.Errorf("%d emails, want one about the deletion", len(mail))
	}
	deletedAgo(w, 29)
	w.RunJob("deletion.erase", nil)
	if rows(w, "responses") != 2 {
		t.Fatal("erased before its time")
	}
	deletedAgo(w, 31)
	w.Call("DELETE", gone.org+"/deletion", nil).Is(http.StatusNotFound)
	w.RunJob("deletion.erase", nil)
	for _, table := range []string{"organizations", "namespaces", "groups", "forms", "responses", "form_versions"} {
		if n := rows(w, table); n != 1 {
			t.Errorf("%d %s are left, want the other one", n, table)
		}
	}
	if n := rows(w, "notifications"); n != 0 {
		t.Errorf("%d notifications are left", n)
	}
	w.Anyone("GET", stays.form+"/answerable", nil).Is(http.StatusOK)
}

// A group on its own, by an admin of its namespace.
func TestDeletingAGroup(t *testing.T) {
	w := api.New(t)
	p := grow(w)
	admin := w.Joined(p.namespace, models.RoleAdmin)
	w.CallAs(admin, "POST", p.namespace+"/deletion", nil).Is(http.StatusForbidden)
	w.CallAs(admin, "POST", p.group+"/deletion", nil).Is(http.StatusNoContent)
	var groups struct{ Items []models.Group }
	w.Call("GET", p.namespace+"/groups", nil).Into(http.StatusOK, &groups)
	if len(groups.Items) != 0 || len(deleted(w, admin)) != 1 {
		t.Errorf("groups = %+v", groups.Items)
	}
	deletedAgo(w, 31)
	w.RunJob("deletion.erase", nil)
	if rows(w, "forms") != 0 || rows(w, "groups") != 0 || rows(w, "namespaces") != 1 {
		t.Error("the wrong things are left")
	}
}
