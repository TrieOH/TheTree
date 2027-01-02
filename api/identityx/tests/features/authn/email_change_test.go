package authn_test

import (
	"net/http"
	"strings"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"
)

// newAPI is one where the project has a domain for its emails to link to.
func newAPI(t *testing.T) *api.API {
	t.Helper()
	f := api.New(t)
	f.Exec(`UPDATE projects SET domain = 'tenant.example.com', domain_token = 't', domain_verified_at = NOW() WHERE id = $1`, f.App.ID)
	return f
}

// changing is somebody who changes their address.
type changing struct {
	*api.API

	who *api.Person
}

// to asks for another address, and gives the tokens in the emails to both.
func (f *changing) to(address string) (before, after string) {
	f.T.Helper()
	f.who.Call(http.MethodPost, "/auth/change-email", api.Object{"new_email": address}).Is(http.StatusNoContent)
	_, before = f.Mailed(f.address())
	_, after = f.Mailed(address)
	return before, after
}

func (f *changing) confirm(token string) apitest.Answer {
	f.T.Helper()
	return f.Call(http.MethodPost, "/auth/change-email:confirm", api.Object{"token": token})
}

// address is the one the account has now.
func (f *changing) address() string {
	f.T.Helper()
	return f.Database.One[string](f.T, `SELECT email FROM actors WHERE id = $1`, f.who.ID)
}

// The address changes once both confirmed, in any order.
func TestChangingTheEmail(t *testing.T) {
	a := newAPI(t)
	for name, tc := range map[string]struct {
		who      *api.Person
		oldFirst bool
	}{
		"platform": {a.Person("platform@example.com"), true}, "project": {a.User(a.App.ID, "project@example.com"), false},
	} {
		f := &changing{a, tc.who}
		first, second := f.to("new-" + name + "@example.com")
		if !tc.oldFirst {
			first, second = second, first
		}
		half := f.confirm(first).Read[models.ConfirmEmailChangeOutput](http.StatusOK)
		if half.Completed || half.OldConfirmed != tc.oldFirst || half.NewConfirmed == tc.oldFirst || f.address() != name+"@example.com" {
			t.Errorf("%s: after one confirmed: %+v, the address is %s", name, half, f.address())
		}
		done := f.confirm(second).Read[models.ConfirmEmailChangeOutput](http.StatusOK)
		if !done.Completed || !done.OldConfirmed || !done.NewConfirmed || f.address() != "new-"+name+"@example.com" {
			t.Errorf("%s: after both confirmed: %+v, the address is %s", name, done, f.address())
		}
		f.who.Call(http.MethodGet, "/auth/introspect", nil).Problem(http.StatusUnauthorized, "token-revoked")
		f.confirm(first).Problem(http.StatusConflict, "email-change-already-completed")
		f.confirm(second).Problem(http.StatusConflict, "email-change-already-completed")
	}
}

func TestChangingTheEmailToATakenOne(t *testing.T) {
	a := newAPI(t)
	f := &changing{a, a.Person("ana@example.com")}
	f.Person("taken@example.com")
	f.who.Call(http.MethodPost, "/auth/change-email", api.Object{"new_email": "ANA@example.com"}).Problem(http.StatusBadRequest, "same-email")

	// Nobody learns that it's taken before they prove that it's theirs.
	before, after := f.to("taken@example.com")
	f.confirm(before).Is(http.StatusOK)
	f.confirm(before).Problem(http.StatusBadRequest, "invalid-email-change-token")
	f.confirm(after).Problem(http.StatusConflict, "email-taken-for-scope")
	if got := f.address(); got != "ana@example.com" {
		t.Errorf("the address is now %s", got)
	}
}

func TestChangingTheEmailTooLate(t *testing.T) {
	a := newAPI(t)
	f := &changing{a, a.Person("ana@example.com")}
	replaced, _ := f.to("first@example.com")
	before, _ := f.to("second@example.com")
	f.confirm(replaced).Problem(http.StatusBadRequest, "invalid-email-change-token")

	f.Exec(`UPDATE email_change_requests SET expires_at = NOW() - INTERVAL '1 minute'`)
	f.confirm(before).Problem(http.StatusGone, "email-change-expired")
	f.RunJob(t, "cleanup_action_tokens")
	if n := f.Database.Count(t, `email_change_requests WHERE completed_at IS NULL`); n != 0 {
		t.Errorf("%d expired requests are still there", n)
	}
}

func TestChangingTheEmailInAProjectWithoutADomain(t *testing.T) {
	f := api.New(t)
	ana := f.User(f.App.ID, "ana@example.com")
	ana.Call(http.MethodPost, "/auth/change-email", api.Object{"new_email": "new@example.com"}).Problem(http.StatusConflict, "project-has-no-domain")
	if n := f.Database.Count(t, `email_change_requests`); n != 0 {
		t.Error("a request was saved that nobody can confirm")
	}
}

func TestTheEmailsLinkToTheProject(t *testing.T) {
	a := newAPI(t)
	f := &changing{a, a.User(a.App.ID, "ana@example.com")}
	f.to("new@example.com")
	for _, address := range []string{"ana@example.com", "new@example.com"} {
		if link, _ := f.Mailed(address); !strings.HasPrefix(link, "https://tenant.example.com/confirm-email-change?token=") {
			t.Errorf("%s was sent to %s", address, link)
		}
	}
}
