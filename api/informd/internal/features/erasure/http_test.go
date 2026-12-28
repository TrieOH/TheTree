package erasure_test

import (
	"net/http"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func count(w *api.API, table string) (n int) {
	w.T.Helper()
	err := w.Pool.QueryRow(w.T.Context(), `SELECT count(*) FROM `+table).Scan(&n)
	if err != nil {
		w.T.Fatal(err)
	}
	return n
}

func namespaceOf(w *api.API, form string) string {
	w.T.Helper()
	var shown models.Form
	w.Call("GET", form, nil).Into(http.StatusOK, &shown)
	return "/namespaces/" + shown.NamespaceID.String()
}

// Someone asks an app to forget them: it does it in every form, also the ones
// that never said who they were.
func TestErasingAnAppUser(t *testing.T) {
	w := api.New(t)
	form, key := w.AppForm(nil, api.Object{"key": "name"})
	namespace := namespaceOf(w, form)
	anonymous := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Feedback", "namespace_id": namespace[len("/namespaces/"):]}).ID()
	w.Publish(anonymous, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "name"})})
	w.Call("PUT", anonymous+"/settings", api.Object{"audience": "app", "anonymous": true}).Is(http.StatusOK)

	answer := func(form, user string) http.Header {
		_, header := w.Session(key, form, api.Object{"user": api.Object{"id": user, "email": user + "@example.com"}})
		w.Send("POST", form+"/responses", api.Object{"answers": api.Object{}}, header).Is(http.StatusCreated)
		return header
	}
	for _, user := range []string{"1", "2"} {
		answer(form, user)
		answer(anonymous, user)
		_, header := w.Session(key, form, api.Object{"user": api.Object{"id": user}})
		w.Send("PUT", form+"/unfinished", api.Object{"answers": api.Object{}}, header).Is(http.StatusOK)
	}
	w.CallAs(w.Joined(namespace, models.RoleMember), "POST", namespace+"/erase-person", api.Object{"kind": "app_user", "id": "1"}).Is(http.StatusForbidden)
	var erased models.Erasure
	w.CallKey(key, "POST", namespace+"/erase-person", api.Object{"kind": "app_user", "id": "1"}).Into(http.StatusOK, &erased)
	if erased != (models.Erasure{Responses: 2, Unfinished: 1}) {
		t.Errorf("erased = %+v", erased)
	}
	if count(w, "responses") != 2 || count(w, "unfinished") != 1 || count(w, "form_sessions") != 3 {
		t.Errorf("%d responses, %d unfinished and %d sessions are left", count(w, "responses"), count(w, "unfinished"), count(w, "form_sessions"))
	}
	entry := api.Entry(t, w.AuditLog(w.Owner, namespace+"/audit-log"), models.AuditPersonErased)
	if entry.After == nil || string(*entry.After) != `{"count": 2}` && string(*entry.After) != `{"count":2}` {
		t.Errorf("entry = %+v", entry)
	}
	// By the address the app said, only where it's known.
	w.CallKey(key, "POST", form+"/erase-person", api.Object{"kind": "email", "id": "2@Example.com"}).Into(http.StatusOK, &erased)
	if erased.Responses != 1 || erased.Unfinished != 1 || count(w, "responses") != 1 {
		t.Errorf("by email = %+v", erased)
	}
}

func TestErasingByEmail(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	w.Call("PUT", form+"/settings", api.Object{"audience": "anyone", "anonymous": true}).Is(http.StatusOK)
	ana, bia := uuid.NewV7(), uuid.NewV7()
	body := api.Object{"answers": api.Object{}}
	w.CallAs(ana, "POST", form+"/responses", body).Is(http.StatusCreated)
	w.CallAs(bia, "POST", form+"/responses", body).Is(http.StatusCreated)
	var links struct{ Items []models.FormLink }
	w.Call("POST", form+"/links", api.Object{"emails": []string{api.AddressOf(ana), api.AddressOf(bia)}}).Into(http.StatusCreated, &links)
	for _, link := range links.Items {
		w.Send("POST", form+"/responses", body, http.Header{"X-Form-Link": {link.Token}}).Is(http.StatusCreated)
	}

	w.Call("POST", form+"/erase-person", api.Object{"kind": "email", "id": "ana"}).Problem(http.StatusBadRequest, "validation")
	var erased models.Erasure
	w.Call("POST", form+"/erase-person", api.Object{"kind": "email", "id": api.AddressOf(ana)}).Into(http.StatusOK, &erased)
	if erased.Responses != 2 || count(w, "responses") != 2 || count(w, "form_links") != 1 {
		t.Errorf("erased = %+v, %d responses and %d links are left", erased, count(w, "responses"), count(w, "form_links"))
	}
	w.Call("POST", form+"/erase-person", api.Object{"kind": "account", "id": bia.String()}).Into(http.StatusOK, &erased)
	if erased.Responses != 1 {
		t.Errorf("by account = %+v", erased)
	}
}
