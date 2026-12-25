package app

import (
	"net/http"
	"strings"
	"testing"

	"payssage/models"
)

// What people send is checked by its type, in every route.
func TestValuesOverHTTP(t *testing.T) {
	w := newWorld(t)
	var org models.Organization
	w.call(http.MethodPost, "/organizations", map[string]any{"name": "Shop", "slug": "my-shop"}).into(http.StatusCreated, &org)
	var wallet models.Wallet
	w.call(http.MethodPost, "/wallets", map[string]any{"name": "Wallet"}).into(http.StatusCreated, &wallet)
	of := "/wallets/" + wallet.ID.String()

	for _, c := range []struct {
		method, path string
		body         map[string]any
		field        string
	}{
		{http.MethodPost, "/organizations", map[string]any{"name": "Shop", "slug": "My shop"}, "slug"},
		{http.MethodPost, "/organizations/" + org.ID.String() + "/invitations", map[string]any{"email": "nope", "role": "member"}, "email"},
		{http.MethodPatch, of + "/fee", map[string]any{"fee_bps": 10001}, "fee_bps"},
		{http.MethodPatch, of + "/settings", map[string]any{"fee_bps": -1}, "fee_bps"},
		{http.MethodPost, of + "/webhooks/endpoints", map[string]any{"name": "app", "url": "ftp://x.dev/hook"}, "url"},
	} {
		got := w.call(c.method, c.path, c.body)
		got.problem(http.StatusBadRequest, "validation")
		if !strings.Contains(string(got.Body), `"field":"`+c.field+`"`) {
			t.Errorf("%s %s: %s, want it to name %s", c.method, c.path, got.Body, c.field)
		}
	}
	w.call(http.MethodPatch, of+"/fee", map[string]any{"fee_bps": 0}).is(http.StatusNoContent)
}
