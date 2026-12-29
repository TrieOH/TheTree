package app_keys_test

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

// places is an organization with a namespace, a group in it and another next
// to it, as paths.
type places struct{ org, namespace, group, other string }

func setup(w *api.API) (p places) {
	org := w.Call("POST", "/organizations", api.Object{"name": "Univents"}).ID()
	namespace := w.Call("POST", "/namespaces", api.Object{"name": "UENF", "organization_id": org}).ID()
	group := func(name string) string {
		return "/groups/" + w.Call("POST", "/namespaces/"+namespace+"/groups", api.Object{"name": name}).ID()
	}
	return places{org: "/organizations/" + org, namespace: "/namespaces/" + namespace, group: group("SECOMP"), other: group("SEENG")}
}

func id(path string) string { return path[strings.LastIndex(path, "/")+1:] }

// An app that does everything on its own, from its organization's key.
func TestKey_BuildsForms(t *testing.T) {
	w := api.New(t)
	key := w.Key(setup(w).org)
	call := func(method, path string, body any) api.Answer { return w.CallKey(key.Key, method, path, body) }

	call("POST", "/namespaces", api.Object{"name": "UFRJ"}).Problem(http.StatusBadRequest, "validation")
	namespace := call("POST", "/namespaces", api.Object{"name": "UFRJ", "organization_id": key.OrganizationID, "external_id": "ufrj"}).ID()
	var found struct{ Items []models.Namespace }
	call("GET", "/namespaces?external_id=ufrj", nil).Into(http.StatusOK, &found)
	if len(found.Items) != 1 || found.Items[0].ID.String() != namespace {
		t.Errorf("namespaces = %+v", found.Items)
	}
	group := call("POST", "/namespaces/"+namespace+"/groups", api.Object{"name": "SIAC"}).ID()
	call("POST", "/forms", api.Object{"title": "Sign-up"}).Problem(http.StatusBadRequest, "validation")
	call("GET", "/forms", nil).Problem(http.StatusBadRequest, "validation")
	form := "/forms/" + call("POST", "/forms", api.Object{"title": "Sign-up", "group_id": group}).ID()
	call("PUT", form+"/tags", api.Object{"tags": []api.Object{{"name": "2026"}}}).Is(http.StatusOK)

	var draft models.Draft
	call("GET", form+"/draft", nil).Into(http.StatusOK, &draft)
	call("PUT", form+"/draft", api.Object{"revision": draft.Revision, "pages": []api.Object{{"title": "Page", "questions": api.Questions(api.Object{"key": "name"})}}}).Is(http.StatusOK)
	call("POST", form+"/publish", nil).Is(http.StatusOK)
	response := form + "/responses/" + w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}).ID()
	name := w.Answerable(form).Pages[0].Questions[0].ID.String()
	call("PUT", response+"/answers", api.Object{"answers": api.Object{name: "Ana"}}).Is(http.StatusOK)
	call("GET", form+"/responses.csv", nil).Is(http.StatusOK)
	call("GET", form+"/results", nil).Is(http.StatusOK)
	call("DELETE", response, nil).Is(http.StatusNoContent)
	call("POST", form+"/duplicate", api.Object{}).Is(http.StatusCreated)
	call("POST", form+"/links", api.Object{"emails": []string{"ana@example.com"}}).Is(http.StatusCreated)
	var forms struct{ Items []models.Form }
	call("GET", "/forms?group_id="+group, nil).Into(http.StatusOK, &forms)
	if len(forms.Items) != 2 || forms.Items[0].CreatedBy != key.ID {
		t.Errorf("forms = %+v", forms.Items)
	}
}

func TestKey_StaysInItsPlace(t *testing.T) {
	w := api.New(t)
	p := setup(w)
	form := func(group string) string {
		return "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Sign-up", "group_id": id(group)}).ID()
	}
	in, out := form(p.group), form(p.other)
	own := w.Form(api.Object{"key": "name"})
	theirs := setup(w)

	for _, c := range []struct {
		of    string
		reach []string
		miss  []string
	}{
		{p.group, []string{p.group, in}, []string{p.namespace, p.other, out, own, theirs.group}},
		{p.namespace, []string{p.namespace, p.group, p.other, in, out}, []string{own, theirs.namespace}},
		{p.org, []string{p.namespace, p.group, in}, []string{own, theirs.namespace, theirs.group}},
	} {
		key := w.Key(c.of).Key
		for _, path := range c.reach {
			w.CallKey(key, "GET", path, nil).Is(http.StatusOK)
		}
		for _, path := range c.miss {
			w.CallKey(key, "GET", path, nil).Problem(http.StatusNotFound, "not-found")
		}
		// These are for people.
		w.CallKey(key, "GET", in+"/members", nil).Is(http.StatusUnauthorized)
		w.CallKey(key, "GET", in+"/audit-log", nil).Is(http.StatusUnauthorized)
		w.CallKey(key, "POST", in+"/invitations", api.Object{"email": "a@example.com", "role": "admin"}).Is(http.StatusUnauthorized)
		w.CallKey(key, "GET", c.of+"/keys", nil).Is(http.StatusUnauthorized)
		w.CallKey(key, "POST", in+"/move", api.Object{"group_id": id(p.other)}).Is(http.StatusUnauthorized)
	}
	var tagged models.Form
	w.Call("PUT", own+"/tags", api.Object{"tags": []api.Object{{"name": "a"}}}).Into(http.StatusOK, &tagged)
	w.CallKey(w.Key(p.org).Key, "DELETE", "/tags/"+tagged.Tags[0].ID.String(), nil).Is(http.StatusNotFound)
}

// Two keys work at once, so one can be swapped without stopping the app.
func TestKey_RevokedAndListed(t *testing.T) {
	w := api.New(t)
	p := setup(w)
	old, fresh := w.Key(p.group), w.Key(p.group)
	w.CallKey(old.Key, "GET", p.group, nil).Is(http.StatusOK)
	w.CallAs(uuid.NewV7(), "DELETE", "/keys/"+old.ID.String(), nil).Is(http.StatusNotFound)
	w.CallAs(w.Joined(p.group, models.RoleMember), "POST", p.group+"/keys", api.Object{"name": "mine"}).Is(http.StatusForbidden)
	w.Call("DELETE", "/keys/"+old.ID.String(), nil).Is(http.StatusNoContent)

	w.CallKey(old.Key, "GET", p.group, nil).Problem(http.StatusUnauthorized, "invalid-app-key")
	w.CallKey(fresh.Key+"x", "GET", p.group, nil).Problem(http.StatusUnauthorized, "invalid-app-key")
	w.CallKey(w.Owner.String(), "GET", p.group, nil).Problem(http.StatusUnauthorized, "invalid-app-key") // an IdentityX key
	w.CallKey(fresh.Key, "GET", p.group, nil).Is(http.StatusOK)

	list := w.Call("GET", p.group+"/keys", nil)
	if strings.Contains(string(list.Body), fresh.Key) {
		t.Error("the list shows the key")
	}
	var keys struct{ Items []models.AppKey }
	list.Into(http.StatusOK, &keys)
	if len(keys.Items) != 2 || keys.Items[0].RevokedAt == nil || keys.Items[1].LastUsedAt == nil {
		t.Errorf("keys = %+v, want the first revoked and the second used", keys.Items)
	}
}

func TestKey_InTheAuditLog(t *testing.T) {
	w := api.New(t)
	p := setup(w)
	key := w.Key(p.group)
	w.Send("POST", "/forms", api.Object{"title": "Sign-up", "group_id": id(p.group)}, http.Header{"X-Api-Key": {key.Key}, "X-Acting-User": {"user-42"}}).Is(http.StatusCreated)
	log := w.AuditLog(w.Owner, p.group+"/audit-log")
	created := api.Entry(t, log, models.AuditFormCreated)
	if created.ActorKind != models.AuditActorKey || *created.ActorID != key.ID || created.KeyName != "app" || created.ClaimedUser != "user-42" {
		t.Errorf("entry = %+v", created)
	}
	if made := api.Entry(t, log, models.AuditKeyCreated); made.ActorKind != models.AuditActorPerson || made.ClaimedUser != "" {
		t.Errorf("entry = %+v", made)
	}
}

func TestKey_Limits(t *testing.T) {
	w := api.New(t)
	p := setup(w)
	busy, calm := w.Key(p.group).Key, w.Key(p.group).Key
	var limited api.Answer
	for range 1000 {
		limited = w.CallKey(busy, "GET", p.group, nil)
		if limited.Status == http.StatusTooManyRequests {
			break
		}
	}
	limited.Problem(http.StatusTooManyRequests, "rate-limited")
	w.CallKey(calm, "GET", p.group, nil).Is(http.StatusOK)
	for range 18 {
		w.Key(p.group)
	}
	w.Call("POST", p.group+"/keys", api.Object{"name": "one more"}).Problem(http.StatusConflict, "too-many-keys")
}
