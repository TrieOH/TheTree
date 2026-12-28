package reports_test

import (
	"net/http"
	"strings"
	"testing"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestReportingAndBlocking(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "password"})
	draft := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Not out yet"}).ID()
	report := func(form string) api.Answer {
		return w.Anyone("POST", form+"/reports", api.Object{"reason": "phishing", "details": "It asks for my password"})
	}
	report(draft).Is(http.StatusNotFound)
	report(form).Is(http.StatusNoContent)
	report(form).Is(http.StatusNoContent)
	report(form).Is(http.StatusNoContent)
	report(form).Is(http.StatusTooManyRequests)
	mail := w.Sent()
	if len(mail) != 1 || mail[0].To != "staff@informd.test" || !strings.Contains(mail[0].Data, "It asks for my password") {
		t.Fatalf("mail = %+v, want one to the staff", mail)
	}

	id := strings.TrimPrefix(form, "/forms/")
	block := "/staff/forms/" + id + "/block"
	w.Call("GET", "/staff/reports", nil).Problem(http.StatusForbidden, "not-staff")
	w.Call("POST", block, api.Object{"reason": "mine"}).Problem(http.StatusForbidden, "not-staff")
	var list models.ReportPage
	w.CallAs(w.Staff, "GET", "/staff/reports?form_id="+id, nil).Into(http.StatusOK, &list)
	if len(list.Items) != 3 {
		t.Errorf("%d reports, want 3", len(list.Items))
	}

	w.CallAs(w.Staff, "POST", block, api.Object{"reason": "It asks for passwords."}).Is(http.StatusNoContent)
	w.Anyone("GET", form+"/answerable", nil).Problem(http.StatusForbidden, "form-blocked")
	w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}).Problem(http.StatusForbidden, "form-blocked")
	var got models.Form
	w.Call("GET", form, nil).Into(http.StatusOK, &got)
	if got.BlockedReason == nil || got.BlockedAt == nil {
		t.Error("the form's people aren't told why")
	}
	if mail = w.Sent(); len(mail) != 2 || mail[1].To != api.AddressOf(w.Owner) || !strings.Contains(mail[1].Data, "It asks for passwords.") {
		t.Errorf("mail = %+v, want the owner told", mail)
	}
	if e := api.Entry(t, w.AuditLog(w.Owner, form+"/audit-log"), models.AuditFormBlocked); *e.ActorID != w.Staff {
		t.Errorf("entry = %+v", e)
	}
	w.CallAs(w.Staff, "DELETE", block, nil).Is(http.StatusNoContent)
	w.Anyone("GET", form+"/answerable", nil).Is(http.StatusOK)
}
