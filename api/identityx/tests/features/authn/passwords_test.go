package authn_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup/api"
)

const newPassword = "N3wS3curePass!"

func TestChangingThePassword(t *testing.T) {
	f := api.New(t)
	for name, project := range map[string]*uuid.UUID{"platform": nil, "project": &f.App.ID} {
		email := name + "@example.com"
		ana := f.Account(email, project)
		phone := api.DecodeTokens(t, f.Login(t, email, api.Password, project), http.StatusOK)
		change := func(current string) *httptest.ResponseRecorder {
			return f.Do(t, http.MethodPost, "/auth/change-password", ana.Token, `{"current_password":"`+current+`","new_password":"`+newPassword+`"}`)
		}

		api.WantProblem(t, change("WrongPassword1!"), http.StatusBadRequest, "invalid-current-password")
		if rec := change(api.Password); rec.Code >= http.StatusMultipleChoices {
			t.Fatalf("change it: %d %s", rec.Code, rec.Body)
		}
		// Everybody is out, and only the new one lets them in.
		f.As(phone.AccessToken).Call(http.MethodGet, "/auth/introspect", nil).Problem(http.StatusUnauthorized, "token-revoked")
		api.WantProblem(t, f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", phone.RefreshToken), http.StatusUnauthorized, "token-revoked")
		api.WantProblem(t, f.Login(t, email, api.Password, project), http.StatusUnauthorized, "invalid-credentials")
		api.DecodeTokens(t, f.Login(t, email, newPassword, project), http.StatusOK)
	}
}

func TestLoggingOutEverywhere(t *testing.T) {
	f := api.New(t)
	ana := f.Account("ana@example.com", &f.App.ID)
	phone := api.DecodeTokens(t, f.Login(t, "ana@example.com", api.Password, &f.App.ID), http.StatusOK)
	ana.Call(http.MethodPost, "/auth/logout-all", nil).Is(http.StatusNoContent)
	for _, token := range []string{ana.Token, phone.AccessToken} {
		f.As(token).Call(http.MethodGet, "/auth/introspect", nil).Problem(http.StatusUnauthorized, "token-revoked")
	}
	api.WantProblem(t, f.Do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", phone.RefreshToken), http.StatusUnauthorized, "token-revoked")
}

func TestForgettingThePassword(t *testing.T) {
	f := api.New(t)
	f.Account("ana@example.com", nil)
	forgot := func(email string) {
		f.Call(http.MethodPost, "/auth/forgot-password", api.Object{"email": email}).Is(http.StatusNoContent)
	}
	reset := func(token string) *httptest.ResponseRecorder {
		return f.Do(t, http.MethodPost, "/auth/reset-password", "", `{"token":"`+token+`","password":"`+newPassword+`"}`)
	}

	forgot("ana@example.com")
	_, late := f.Mailed("ana@example.com")
	// The token itself still says it's valid: the record of it is what counts.
	f.Exec(`UPDATE action_tokens SET created_at = NOW() - INTERVAL '2 hours', expires_at = NOW() - INTERVAL '1 hour'`)
	api.WantProblem(t, reset(late), http.StatusBadRequest, "action-token-expired")
	api.DecodeTokens(t, f.Login(t, "ana@example.com", api.Password, nil), http.StatusOK)

	forgot("ana@example.com")
	_, token := f.Mailed("ana@example.com")
	if rec := reset(token); rec.Code >= http.StatusMultipleChoices {
		t.Fatalf("reset: %d %s", rec.Code, rec.Body)
	}
	api.DecodeTokens(t, f.Login(t, "ana@example.com", newPassword, nil), http.StatusOK)

	// Nobody learns who has an account, or that it has no password.
	f.Provider.As("bia-google", "bia@example.com")
	api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated)
	forgot("bia@example.com")
	forgot("nobody@example.com")
	f.Jobs.Work(t)
	if n := len(f.Mail.To(t, "bia@example.com")) + len(f.Mail.To(t, "nobody@example.com")); n != 0 {
		t.Errorf("%d emails to who has no password to reset", n)
	}
}

// Whoever signed up with a provider sets a first password, once, even when they
// send it many times at the same time.
func TestSettingAFirstPassword(t *testing.T) {
	f := api.New(t)
	f.Provider.As("ana-google", "ana@example.com")
	const n = 4
	devices := make([]string, n)
	for i := range devices {
		devices[i] = api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated).AccessToken
	}
	api.WantProblem(t, f.Do(t, http.MethodPost, "/auth/change-password", devices[0],
		`{"current_password":"AnyPassword1!","new_password":"`+newPassword+`"}`), http.StatusForbidden, "password-setup-required")

	statuses := make(chan int, n)
	for _, token := range devices {
		go func() {
			statuses <- f.Do(t, http.MethodPost, "/auth/set-password", token, `{"password":"`+api.Password+`"}`).Code
		}()
	}
	got := map[int]int{}
	for range n {
		got[<-statuses]++
	}
	// The one that sets it ends the other sessions.
	if got[http.StatusOK] != 1 || got[http.StatusConflict]+got[http.StatusUnauthorized] != n-1 {
		t.Errorf("answered %v, want one of %d to set it", got, n)
	}
	ana := api.DecodeTokens(t, f.Login(t, "ana@example.com", api.Password, nil), http.StatusOK).AccessToken
	f.As(ana).Call(http.MethodPost, "/auth/set-password", api.Object{"password": newPassword}).Problem(http.StatusConflict, "password-already-set")
}

// Of the first setups sent at once, one makes the platform's admin. After it
// there's no other.
func TestSettingUpThePlatform(t *testing.T) {
	f := api.New(t)
	f.Exec(`TRUNCATE actors CASCADE`)
	api.Must(t, "keys to sign with", f.Keys.Rotate(t.Context()))
	const n = 4
	setup := func() int {
		return f.Do(t, http.MethodPost, "/auth/setup", "", `{"email":"admin@example.com","password":"`+api.Password+`"}`).Code
	}
	statuses := make(chan int, n)
	for range n {
		go func() { statuses <- setup() }()
	}
	got := map[int]int{}
	for range n {
		got[<-statuses]++
	}
	if got[http.StatusCreated] != 1 || got[http.StatusConflict] != n-1 {
		t.Errorf("answered %v, want one of %d to do it", got, n)
	}
	if status := setup(); status != http.StatusConflict {
		t.Errorf("one more setup got %d", status)
	}
	if n := f.Database.Count(t, `actors`); n != 1 {
		t.Errorf("%d accounts, want the admin's", n)
	}
}
