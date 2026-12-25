package app

import (
	"net/http"
	"testing"

	"payssage/internal/config"
)

func TestLegal_OverdueCanOnlyLeave(t *testing.T) {
	w := newWorld(t, func(cfg *config.Config) { cfg.LegalAcceptanceRequired = true })
	org := w.newOrg()
	overdue := "overdue:" + w.owner.String()

	w.call("GET", "/wallets", nil).is(http.StatusOK)
	w.callAs(overdue, "GET", "/wallets", nil).problem(http.StatusForbidden, "legal-acceptance-overdue")
	w.callAs(overdue, "POST", "/wallets", object{"name": "Main"}).problem(http.StatusForbidden, "legal-acceptance-overdue")

	w.callAs(overdue, "GET", "/me/closing", nil).is(http.StatusOK)
	w.callAs(overdue, "GET", "/organizations", nil).is(http.StatusOK)
	w.callAs(overdue, "POST", "/me/closing", nil).problem(http.StatusConflict, "account-in-use")
	w.callAs(overdue, "POST", "/organizations/"+org+"/deletion", nil).is(http.StatusNoContent)
}

func TestLegal_OffByDefault(t *testing.T) {
	w := newWorld(t)
	w.callAs("overdue:"+w.owner.String(), "GET", "/wallets", nil).is(http.StatusOK)
}
