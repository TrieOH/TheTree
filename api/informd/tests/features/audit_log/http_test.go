package audit_log_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestAudit_WhoDidWhat(t *testing.T) {
	w := api.New(t)
	namespace := w.Call("POST", "/namespaces", api.Object{"name": "Main"}).ID()
	form := w.Call("POST", "/forms", api.Object{"title": "Feedback", "namespace_id": namespace}).ID()
	member, stranger := w.Joined("/namespaces/"+namespace, "member"), w.Person()
	w.Call("PATCH", "/namespaces/"+namespace+"/members/"+member.ID.String(), api.Object{"role": "member"}).Is(http.StatusOK)
	w.Publish("/forms/"+form, api.Object{"title": "One", "questions": api.Questions(api.Object{"key": "name"})})

	all := w.AuditLog(w.Owner, "/namespaces/"+namespace+"/audit-log")
	created := api.Entry(t, all, models.AuditFormCreated)
	if *created.ActorID != w.Owner.ID || created.FormID.String() != form || !created.Important || !strings.Contains(string(*created.After), "Feedback") {
		t.Errorf("created = %+v", created)
	}
	if edited := api.Entry(t, all, models.AuditFormEdited); edited.Important {
		t.Error("an edit is an everyday action")
	}
	if changed := api.Entry(t, all, models.AuditMemberRole); *changed.TargetID != member.ID {
		t.Errorf("changed = %+v", changed)
	}

	log := "/forms/" + form + "/audit-log"
	first := w.AuditLog(w.Owner, log+"?limit=1")
	second := w.AuditLog(w.Owner, log+"?limit=1&cursor="+first.NextCursor.String())
	if len(first.Items) != 1 || len(second.Items) != 1 || first.Items[0].ID == second.Items[0].ID {
		t.Errorf("the second page doesn't follow the first")
	}
	if mine := w.AuditLog(member, "/me/audit-log"); len(mine.Items) != 0 {
		t.Errorf("the member did %+v, want nothing", mine.Items)
	}
	w.CallAs(member, "GET", log, nil).Is(http.StatusForbidden)
	w.CallAs(stranger, "GET", log, nil).Is(http.StatusNotFound)
}

func TestAudit_OnlyGrows(t *testing.T) {
	w := api.New(t)
	form := w.Call("POST", "/forms", api.Object{"title": "Feedback"}).ID()
	w.Save("/forms/"+form, api.Object{"title": "One", "questions": api.Questions(api.Object{"key": "name"})})
	for _, change := range []string{`UPDATE audit_log SET failed = true`, `DELETE FROM audit_log`} {
		_, err := w.DB.Pool.Exec(t.Context(), change)
		if err == nil {
			t.Errorf("%s went through", change)
		}
	}
	for _, old := range []struct {
		important bool
		months    int
	}{{false, 6}, {true, 6}, {true, 60}} {
		_, err := w.DB.Pool.Exec(t.Context(), `INSERT INTO audit_log (id, occurred_at, action, important, failed, actor_kind, ip) VALUES ($1, $2, 'old', $3, false, 'informd', '')`,
			uuid.NewV7(), time.Now().AddDate(0, -old.months, -1), old.important)
		if err != nil {
			t.Fatal(err)
		}
	}
	w.RunJob("audit.cleanup", nil)
	var kept int
	err := w.DB.Pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE action = 'old'`).Scan(&kept)
	if err != nil || kept != 1 {
		t.Errorf("kept %d of 3, want the important one of 6 months (%v)", kept, err)
	}

	// A change that can't be recorded doesn't happen.
	_, err = w.DB.Pool.Exec(t.Context(), `ALTER TABLE audit_log RENAME TO gone`)
	if err != nil {
		t.Fatal(err)
	}
	w.Call("POST", "/forms/"+form+"/publish", nil).Is(http.StatusInternalServerError)
	_, err = w.DB.Pool.Exec(t.Context(), `ALTER TABLE gone RENAME TO audit_log`)
	if err != nil {
		t.Fatal(err)
	}
	w.Call("POST", "/forms/"+form+"/publish", nil).Is(http.StatusOK)
}
