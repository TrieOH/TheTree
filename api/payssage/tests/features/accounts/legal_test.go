package accounts_test

import (
	"net/http"
	"testing"
	"time"

	"payssage/internal/app"
	"payssage/internal/testsetup/api"
)

func TestLegal_OverdueCanOnlyLeave(t *testing.T) {
	w := api.New(t, func(cfg *app.Config) { cfg.LegalAcceptanceRequired = true })
	org := w.NewOrg()
	w.Call("GET", "/wallets", nil).Is(http.StatusOK)

	w.Owner.MustAcceptBy(time.Now().Add(-time.Minute))
	w.Call("GET", "/wallets", nil).Problem(http.StatusForbidden, "legal-acceptance-overdue")
	w.Call("POST", "/wallets", api.Object{"name": "Main"}).Problem(http.StatusForbidden, "legal-acceptance-overdue")

	w.Call("GET", "/me/closing", nil).Is(http.StatusOK)
	w.Call("GET", "/organizations", nil).Is(http.StatusOK)
	w.Call("POST", "/me/closing", nil).Problem(http.StatusConflict, "account-in-use")
	w.Call("POST", "/organizations/"+org+"/deletion", nil).Is(http.StatusNoContent)
}

func TestLegal_OffByDefault(t *testing.T) {
	w := api.New(t)
	w.Owner.MustAcceptBy(time.Now().Add(-time.Minute))
	w.Call("GET", "/wallets", nil).Is(http.StatusOK)
}
