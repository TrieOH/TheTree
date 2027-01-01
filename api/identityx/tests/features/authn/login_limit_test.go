package authn_test

import (
	"net/http"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup/api"
)

// A wrong password and an email nobody has run out alike, however the email is
// written.
func TestLoginsAreLimited(t *testing.T) {
	f := api.New(t)
	f.Register(t, "ana@example.com", api.Password, nil)
	for email, again := range map[string]string{"ana@example.com": " ANA@example.com", "nobody@example.com": " NOBODY@example.com"} {
		for range 10 {
			api.WantProblem(t, f.Login(t, email, "WrongPassword1!", nil), http.StatusUnauthorized, "invalid-credentials")
		}
		api.WantProblem(t, f.Login(t, again, "WrongPassword1!", nil), http.StatusTooManyRequests, "rate-limited")
	}
}

// A project's server names its users' IPs only for logins to that project.
func TestLoginsCountByTheUserOfTheProjectsServer(t *testing.T) {
	f := api.New(t)
	owner := f.AppOwner()
	key, other := f.APIKey(t, owner.Token, f.App.ID), new(f.Project(owner, nil, "other").ID)
	for name, tc := range map[string]struct {
		project   *uuid.UUID
		separated bool
	}{
		"itself": {&f.App.ID, true}, "another": {other, false}, "identityx": {nil, false},
	} {
		from := func(ip string) int {
			return f.Do(t, http.MethodPost, "/auth/login"+api.ScopeQuery(tc.project), "",
				`{"email":"`+name+`@example.com","password":"WrongPassword1!"}`, "X-Client-IP", ip, "X-Client-IP-Key", key).Code
		}
		for range 11 {
			from("203.0.113.7")
		}
		if limited := from("198.51.100.1") == http.StatusTooManyRequests; limited == tc.separated {
			t.Errorf("a login to %s: after a stranger ran out, the owner was limited: %v", name, limited)
		}
	}
}
