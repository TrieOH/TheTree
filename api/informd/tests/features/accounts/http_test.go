package accounts_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func namespaceWithForm(w *api.API) (namespace, form string) {
	w.T.Helper()
	id := w.Call("POST", "/namespaces", api.Object{"name": "UENF"}).ID()
	form = "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Sign-up", "namespace_id": id}).ID()
	w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "name"})})
	return "/namespaces/" + id, form
}

func closed(w *api.API, who uuid.UUID) bool {
	_, closed := w.Closed.Load(who)
	return closed
}

func TestClosing_ComesBackTogether(t *testing.T) {
	w := api.New(t)
	namespace, form := namespaceWithForm(w)
	own, old := w.Form(api.Object{"key": "name"}), w.Form(api.Object{"key": "name"})
	w.Call("POST", old+"/deletion", nil).Is(http.StatusNoContent)

	var preview models.Closing
	w.Call("GET", "/me/closing", nil).Into(http.StatusOK, &preview)
	if len(preview.Namespaces) != 1 || len(preview.Forms) != 1 || len(preview.Organizations) != 0 {
		t.Errorf("preview = %+v", preview)
	}
	w.Call("POST", "/me/closing", nil).Is(http.StatusNoContent)
	if !closed(w, w.Owner) {
		t.Fatal("the account is still open in IdentityX")
	}
	for _, f := range []string{form, own} {
		w.Anyone("GET", f+"/answerable", nil).Is(http.StatusNotFound)
	}
	// A token from before works for some minutes, and brings nothing back.
	w.Call("GET", "/forms", nil).Is(http.StatusOK)
	w.RunJob("accounts.check", nil)
	w.Call("GET", namespace, nil).Problem(http.StatusConflict, "deleted")

	w.Closed.Delete(w.Owner) // they signed in again
	w.Call("GET", "/namespaces", nil).Is(http.StatusOK)
	for _, f := range []string{form, own} {
		w.Anyone("GET", f+"/answerable", nil).Is(http.StatusOK)
	}
	w.Call("GET", old, nil).Problem(http.StatusConflict, "deleted")
}

func TestClosing_WhoOwnsAnOrganization(t *testing.T) {
	w := api.New(t)
	org := w.Call("POST", "/organizations", api.Object{"name": "Univents"}).ID()
	refused := w.Call("POST", "/me/closing", nil)
	refused.Problem(http.StatusConflict, "account-in-use")
	if !strings.Contains(string(refused.Body), "Univents") || closed(w, w.Owner) {
		t.Errorf("refused = %s", refused.Body)
	}
	w.Call("POST", "/organizations/"+org+"/deletion", nil).Is(http.StatusNoContent)
	w.Call("POST", "/me/closing", nil).Is(http.StatusNoContent)
}

func TestClosing_IdentityXFails(t *testing.T) {
	for name, c := range map[string]struct {
		answer func(*api.API, http.ResponseWriter, uuid.UUID)
		status int
		open   bool
	}{
		"refuses": {func(_ *api.API, rw http.ResponseWriter, _ uuid.UUID) { rw.WriteHeader(http.StatusConflict) }, http.StatusConflict, true},
		"is down": {func(_ *api.API, rw http.ResponseWriter, _ uuid.UUID) { rw.WriteHeader(http.StatusBadGateway) }, http.StatusServiceUnavailable, true},
		"does it and is silent": {func(w *api.API, rw http.ResponseWriter, who uuid.UUID) {
			w.Closed.Store(who, time.Now())
			rw.WriteHeader(http.StatusBadGateway)
		}, http.StatusNoContent, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := api.New(t)
			_, form := namespaceWithForm(w)
			w.Closing = func(rw http.ResponseWriter, who uuid.UUID) { c.answer(w, rw, who) }
			w.Call("POST", "/me/closing", nil).Is(c.status)
			if open := w.Anyone("GET", form+"/answerable", nil).Status == http.StatusOK; open != c.open {
				t.Errorf("the form is open = %v, want %v", open, c.open)
			}
		})
	}
}

// Someone closes their account in IdentityX, without Informd.
func TestClosing_BehindOurBack(t *testing.T) {
	w := api.New(t)
	_, form := namespaceWithForm(w)
	other := uuid.NewV7()
	theirs := "/namespaces/" + w.CallAs(other, "POST", "/namespaces", api.Object{"name": "UFRJ"}).ID()
	w.Join(theirs, w.Owner, models.RoleMember)
	w.Closed.Store(w.Owner, time.Now().Add(-time.Hour))
	w.RunJob("accounts.check", nil)
	w.Anyone("GET", form+"/answerable", nil).Is(http.StatusNotFound)

	// Everything disappears at the same time.
	for _, update := range []string{
		`UPDATE closed_accounts SET closed_at = closed_at - interval '30 days'`,
		`UPDATE namespaces SET deleted_at = deleted_at - interval '30 days'`,
		`UPDATE forms SET deleted_at = deleted_at - interval '30 days'`,
	} {
		_, err := w.Pool.Exec(t.Context(), update)
		if err != nil {
			t.Fatal(err)
		}
	}
	w.RunJob("deletion.erase", nil)
	w.RunJob("accounts.check", nil)
	var left int
	err := w.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM closed_accounts) + (SELECT count(*) FROM forms) + (SELECT count(*) FROM members WHERE user_id = $1)`, w.Owner).Scan(&left)
	if err != nil || left != 0 {
		t.Errorf("%d rows are left, %v", left, err)
	}
	w.CallAs(other, "GET", theirs, nil).Is(http.StatusOK)
}
