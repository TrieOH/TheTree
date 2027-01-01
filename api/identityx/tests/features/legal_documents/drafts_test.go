package legal_documents_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"

	"github.com/TrieOH/ts/kit/jobs"
)

func inBrasilia(days int) string {
	return time.Now().In(models.Brasilia).AddDate(0, 0, days).Format(time.DateOnly)
}

// save saves the draft of a major.
func (f *fixture) save(who *api.Person, content string) models.LegalDraft {
	f.T.Helper()
	return who.Call(http.MethodPut, f.terms+"/draft", api.Object{"change": "major", "summary": "Changed.", "content": content}).Read[models.LegalDraft](http.StatusOK)
}

func (f *fixture) schedule(who *api.Person, hash, on string, reaches int) apitest.Answer {
	f.T.Helper()
	return who.Call(http.MethodPost, f.terms+"/draft:schedule", api.Object{"publish_on": on, "hash": hash, "affected_users": reaches})
}

func (f *fixture) draft() models.LegalDraft {
	f.T.Helper()
	return f.owner.Call(http.MethodGet, f.terms+"/draft", nil).Read[models.LegalDraft](http.StatusOK)
}

func TestDrafting(t *testing.T) {
	f := newFixture(t)
	admin := f.Person("admin@example.com")
	f.Join(api.ProjectPath(f.project, ""), f.owner, admin, models.InvitationRoleAdmin)
	draft, edited := f.save(f.owner, "one"), f.save(f.owner, "one, edited")
	if edited.Hash == draft.Hash || f.draft().Content != "one, edited" {
		t.Fatalf("editing: %+v", edited)
	}
	f.user.Call(http.MethodGet, f.terms+"/draft", nil).Problem(http.StatusForbidden, "insufficient-role")
	f.version("").Problem(http.StatusNotFound, "not-found") // it isn't published

	// Not soon: the daily run counts a day from an hour before it starts.
	soon := inBrasilia(2)
	f.schedule(f.owner, draft.Hash, soon, 1).Problem(http.StatusConflict, "legal-draft-changed")
	f.schedule(admin, edited.Hash, soon, 1).Problem(http.StatusForbidden, "insufficient-role")
	for _, on := range []string{inBrasilia(0), "2020-01-01", "soon"} {
		f.refused(f.schedule(f.owner, edited.Hash, on, 1), http.StatusBadRequest, "validation", "a day after today")
	}
	f.schedule(f.owner, edited.Hash, soon, 5).Problem(http.StatusConflict, "legal-affected-users-mismatch")
	if got := f.schedule(f.owner, edited.Hash, soon, 1).Read[models.LegalDraft](http.StatusOK); got.PublishOn == nil || *got.PublishOn != soon {
		t.Fatalf("scheduled: %+v", got)
	}
	f.RunJob(t, "legal_documents.daily")
	if f.draft().PublishOn == nil {
		t.Error("it's not its day yet")
	}

	// Any edit takes back what the owner approved.
	if again := f.save(admin, "one, by an admin"); again.PublishOn != nil {
		t.Error("an edited draft must come off its schedule")
	}
	f.schedule(f.owner, f.draft().Hash, soon, 1).Is(http.StatusOK)
	if off := admin.Call(http.MethodPost, f.terms+"/draft:unschedule", nil).Read[models.LegalDraft](http.StatusOK); off.PublishOn != nil {
		t.Errorf("unscheduled: %+v", off)
	}
	admin.Call(http.MethodDelete, f.terms+"/draft", nil).Is(http.StatusNoContent)
	admin.Call(http.MethodDelete, f.terms+"/draft", nil).Problem(http.StatusNotFound, "not-found")

	if n := f.Database.Count(t, `audit_log WHERE action LIKE 'legal_draft.%' AND outcome = 'success'`); n != 7 {
		t.Errorf("want 7 audit entries (3 saved, 2 scheduled, 1 unscheduled, 1 deleted), got %d", n)
	}
	if n := f.Database.Count(t, `audit_log WHERE action = 'legal_draft.scheduled' AND outcome = 'failure'`); n != 3 {
		t.Errorf("want an entry for each of the 3 refused schedules, got %d", n)
	}
}

// due makes a scheduled draft's day come.
func (f *fixture) due(content string) {
	f.T.Helper()
	f.schedule(f.owner, f.save(f.owner, content).Hash, inBrasilia(1), 1).Is(http.StatusOK)
	f.Exec(`UPDATE legal_document_drafts SET publish_at = NOW()`)
}

func TestAScheduledDraftIsPublished(t *testing.T) {
	f := newFixture(t)
	f.due("one")
	f.human("since@example.com")

	var wg sync.WaitGroup
	for range 4 { // the job can run more than once at a time
		wg.Go(func() {
			if got := f.Jobs.Run(t, "legal_documents.daily", nil); got != jobs.Done {
				t.Errorf("daily: %s", got)
			}
		})
	}
	wg.Wait()
	doc := f.version("").Read[models.LegalDocument](http.StatusOK)
	if doc.Version.String() != "1.0" || time.Until(doc.EffectiveAt) < 29*day || f.Database.Count(t, `legal_documents`) != 1 {
		t.Errorf("published %+v", doc)
	}
	f.owner.Call(http.MethodGet, f.terms+"/draft", nil).Problem(http.StatusNotFound, "not-found")
	if n := f.Database.Count(t, `audit_log WHERE action = 'legal_document.published' AND target_id = $1 AND actor_kind = 'system' AND after::text LIKE '%' || $2 || '%'`,
		doc.ID, f.owner.ID.String()); n != 1 {
		t.Error("the entry names the job and who scheduled it")
	}
	f.Jobs.Work(t)
	f.wantEmailed("the announcement", "since@example.com", "user@example.com")
}

// A schedule is only as good as whoever made it, on the day.
func TestAScheduledDraftIsRefused(t *testing.T) {
	f := newFixture(t)
	f.due("one")
	heir := f.Person("heir@example.com")
	f.Exec(`UPDATE projects SET owner_id = $1 WHERE id = $2`, heir.ID, f.project.ID)
	for range 2 {
		f.RunJob(t, "legal_documents.daily")
	}
	f.version("").Problem(http.StatusNotFound, "not-found")
	if n := f.Database.Count(t, `legal_document_drafts WHERE project_id = $1 AND publish_at IS NULL`, f.project.ID); n != 1 {
		t.Error("the draft stays, unscheduled")
	}
	if list := f.told(heir, models.NotificationLegalUnscheduled); len(list) != 1 || !strings.Contains(string(list[0].Payload), "not_allowed") {
		t.Errorf("the owner is told once: %+v", list)
	}
}
