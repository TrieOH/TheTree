package accounts_test

import (
	"net/http"
	"testing"

	"payssage/internal/app"
	"payssage/internal/testsetup/api"
)

func TestLegal_OverdueCanOnlyLeave(t *testing.T) {
	w := api.New(t, func(cfg *app.Config) { cfg.LegalAcceptanceRequired = true })
	org := w.NewOrg()
	overdue := "overdue:" + w.Owner.String()

	w.Call("GET", "/wallets", nil).Is(http.StatusOK)
	w.CallAs(overdue, "GET", "/wallets", nil).Problem(http.StatusForbidden, "legal-acceptance-overdue")
	w.CallAs(overdue, "POST", "/wallets", api.Object{"name": "Main"}).Problem(http.StatusForbidden, "legal-acceptance-overdue")

	w.CallAs(overdue, "GET", "/me/closing", nil).Is(http.StatusOK)
	w.CallAs(overdue, "GET", "/organizations", nil).Is(http.StatusOK)
	w.CallAs(overdue, "POST", "/me/closing", nil).Problem(http.StatusConflict, "account-in-use")
	w.CallAs(overdue, "POST", "/organizations/"+org+"/deletion", nil).Is(http.StatusNoContent)
}

func TestLegal_OffByDefault(t *testing.T) {
	w := api.New(t)
	w.CallAs("overdue:"+w.Owner.String(), "GET", "/wallets", nil).Is(http.StatusOK)
}
