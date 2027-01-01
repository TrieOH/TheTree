package accounts_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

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
	if w.Owner.ClosedAt() == nil {
		t.Fatal("the account is still open in IdentityX")
	}
	for _, f := range []string{form, own} {
		w.Anyone("GET", f+"/answerable", nil).Is(http.StatusNotFound)
	}
	// A token from before works for some minutes, and brings nothing back.
	w.Call("GET", "/forms", nil).Is(http.StatusOK)
	w.RunJob("accounts.check", nil)
	w.Call("GET", namespace, nil).Problem(http.StatusConflict, "deleted")

	w.Owner.Reopen() // they signed in again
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
	if !strings.Contains(string(refused.Body), "Univents") || w.Owner.ClosedAt() != nil {
		t.Errorf("refused = %s", refused.Body)
	}
	w.Call("POST", "/organizations/"+org+"/deletion", nil).Is(http.StatusNoContent)
	w.Call("POST", "/me/closing", nil).Is(http.StatusNoContent)
}

func TestClosing_IdentityXFails(t *testing.T) {
	for name, c := range map[string]struct {
		closes       bool // before it answers
		answer, want int
		open         bool
	}{
		"refuses":               {false, http.StatusConflict, http.StatusConflict, true},
		"is down":               {false, http.StatusBadGateway, http.StatusServiceUnavailable, true},
		"does it and is silent": {true, http.StatusBadGateway, http.StatusNoContent, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := api.New(t)
			w.Instead("POST /auth/deactivate", func(rw http.ResponseWriter, _ *http.Request) {
				if c.closes {
					w.Owner.Close()
				}
				rw.WriteHeader(c.answer)
			})
			_, form := namespaceWithForm(w)
			w.Call("POST", "/me/closing", nil).Is(c.want)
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
	other := w.Person()
	theirs := "/namespaces/" + w.CallAs(other, "POST", "/namespaces", api.Object{"name": "UFRJ"}).ID()
	w.Join(theirs, w.Owner, models.RoleMember)
	w.Owner.CloseAt(time.Now().Add(-time.Hour))
	w.RunJob("accounts.check", nil)
	w.Anyone("GET", form+"/answerable", nil).Is(http.StatusNotFound)

	// Everything disappears at the same time.
	for _, update := range []string{
		`UPDATE closed_accounts SET closed_at = closed_at - interval '30 days'`,
		`UPDATE namespaces SET deleted_at = deleted_at - interval '30 days'`,
		`UPDATE forms SET deleted_at = deleted_at - interval '30 days'`,
	} {
		_, err := w.DB.Pool.Exec(t.Context(), update)
		if err != nil {
			t.Fatal(err)
		}
	}
	w.RunJob("deletion.erase", nil)
	w.RunJob("accounts.check", nil)
	var left int
	err := w.DB.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM closed_accounts) + (SELECT count(*) FROM forms) + (SELECT count(*) FROM members WHERE user_id = $1)`, w.Owner.ID).Scan(&left)
	if err != nil || left != 0 {
		t.Errorf("%d rows are left, %v", left, err)
	}
	w.CallAs(other, "GET", theirs, nil).Is(http.StatusOK)
}
