package reports

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"IdentityX/gen/errs"
)

func TestCheck(t *testing.T) {
	answers := map[string]struct {
		status int
		body   string
		want   error
	}{
		"good":         {http.StatusOK, `{"success":true}`, nil},
		"used":         {http.StatusOK, `{"success":false,"error-codes":["timeout-or-duplicate"]}`, errs.ErrBotCheckFailed},
		"made-up":      {http.StatusOK, `{"success":false,"error-codes":["invalid-input-response"]}`, errs.ErrBotCheckFailed},
		"wrong-secret": {http.StatusOK, `{"success":false,"error-codes":["invalid-input-secret"]}`, errs.ErrBotCheckUnavailable},
		"failing":      {http.StatusInternalServerError, `oops`, errs.ErrBotCheckUnavailable},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("secret") != "s" {
			t.Errorf("secret = %q", r.FormValue("secret"))
		}
		a := answers[r.FormValue("response")]
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(a.status)
		_, _ = w.Write([]byte(a.body))
	}))
	check := NewBotCheck("s")
	check.url = srv.URL
	for token, a := range answers {
		err := check.Check(t.Context(), &token)
		if !errors.Is(err, a.want) {
			t.Errorf("%s: %v, want %v", token, err, a.want)
		}
	}
	for _, missing := range []*string{nil, new("")} {
		err := check.Check(t.Context(), missing)
		if !errors.Is(err, errs.ErrBotCheckFailed) {
			t.Errorf("no token: %v", err)
		}
	}
	srv.Close()
	err := check.Check(t.Context(), new("good"))
	if !errors.Is(err, errs.ErrBotCheckUnavailable) {
		t.Errorf("Cloudflare is down: %v", err)
	}
	err = NewBotCheck("").Check(t.Context(), nil)
	if err != nil {
		t.Errorf("without a secret there is no check: %v", err)
	}
}
