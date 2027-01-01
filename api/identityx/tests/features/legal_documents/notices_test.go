package legal_documents_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// emailed is who got an email since the last call, sorted.
func (f *fixture) emailed() []string {
	f.T.Helper()
	var out []string
	for _, e := range f.Mail.All(f.T) {
		for _, to := range e.To {
			out = append(out, to.Address)
		}
	}
	f.Mail.Clean(f.T)
	slices.Sort(out)
	return out
}

func (f *fixture) wantEmailed(when string, want ...string) {
	f.T.Helper()
	if got := f.emailed(); !slices.Equal(got, want) {
		f.T.Errorf("%s: emailed %v, want %v", when, got, want)
	}
}

func (f *fixture) told(who *api.Person, kind string) []models.Notification {
	f.T.Helper()
	return who.Call(http.MethodGet, "/me/notifications?kind="+kind, nil).Read[models.NotificationList](http.StatusOK).Items
}

// inEffectIn stores a major that takes effect in d, which publishing would
// refuse for being too soon. A nil project is the platform.
func (f *fixture) inEffectIn(project *uuid.UUID, major int, d time.Duration) *models.LegalDocument {
	f.T.Helper()
	doc, err := f.DB.InsertLegalDocument(f.T.Context(), db.InsertLegalDocumentParams{
		Kind: models.LegalTerms, ProjectID: project, Major: major, Change: models.LegalMajor,
		Summary: "Changed.", Content: "Text", ContentHash: "hash", EffectiveAt: time.Now().Add(d),
	})
	api.Must(f.T, "publish", err)
	return doc
}

func TestThePlatformsNotices(t *testing.T) {
	f := newFixture(t)
	_, token := f.PlatformAdmin(t, "super@example.com", models.PlatformRoleSuperAdmin)
	admin := f.As(token)
	f.Jobs.Work(t)
	f.emailed()
	terms := func(version, change, body string) legal_documents.PlatformDocument {
		return platformDoc(t, models.LegalTerms, version, change, false, body)
	}
	current := func(when, want string) {
		t.Helper()
		if got := f.platform(models.LegalTerms).Version.String(); got != want {
			t.Errorf("%s: %s is the current one, want %s", when, got, want)
		}
	}

	// The first of both is only told in-app.
	f.start(terms("1.0", "major", "terms"), platformDoc(t, models.LegalPrivacyPolicy, "1.0", "major", false, "policy"))
	f.Jobs.Work(t)
	f.wantEmailed("the first versions")
	ofAdmin := admin.Call(http.MethodGet, "/me/notifications?kind="+models.NotificationLegalPublished, nil).Read[models.NotificationList](http.StatusOK).Items
	if n := len(f.told(f.owner, models.NotificationLegalPublished)); n != 2 || len(ofAdmin) != 2 {
		t.Errorf("want both documents in-app, got %d and %d", n, len(ofAdmin))
	}
	if got := f.told(f.user, models.NotificationLegalPublished); len(got) != 0 {
		t.Error("a project's user isn't the platform's")
	}

	// The second by email too, to super admins as well.
	f.start(terms("2.0", "major", "new terms"))
	f.Jobs.Work(t)
	f.wantEmailed("the second version", "owner@example.com", "owner@trieoh.com", "super@example.com") // one of them owns App

	// A withdrawn major stays gone, whatever file the next start carries.
	const withdraw = "/legal-documents/terms/versions/2.0:withdraw"
	f.owner.Call(http.MethodPost, withdraw, nil).Problem(http.StatusForbidden, "insufficient-role")
	admin.Call(http.MethodPost, withdraw, nil).Is(http.StatusOK)
	f.start(terms("2.0", "major", "new terms"))
	f.start(terms("2.1", "revision", "newer terms"))
	current("after the withdrawal", "1.0")
	f.start(terms("3.0", "major", "newest terms"))
	current("the next major", "3.0")
}

// A person's standing decides who is reminded, blocked and counted.
func TestStanding(t *testing.T) {
	f := newFixture(t)
	late, next := f.inEffectIn(&f.project.ID, 1, -day), f.inEffectIn(&f.project.ID, 2, 10*day)
	due := func(who *models.Actor) *time.Time {
		t.Helper()
		at, err := f.LegalDocuments.AcceptanceDue(t.Context(), who)
		api.Must(t, "due", err)
		return at
	}
	// Each request with a new token, as the deadline is in it.
	asks := func(who *api.Person, path string) api.Object {
		t.Helper()
		answer := f.As(f.Token(t, who.Actor)).Call(http.MethodGet, path, nil)
		var body api.Object
		answer.Into(answer.Status, &body)
		return body
	}
	const anything = "/me/notifications"

	if at := due(f.user.Actor); at == nil || !at.Equal(late.EffectiveAt) {
		t.Errorf("the first missed deadline counts, got %v", at)
	}
	if got := asks(f.user, anything); got["items"] == nil {
		t.Errorf("blocked with the switch off: %v", got)
	}
	f.RequireLegal()
	if got := asks(f.user, anything); got["status"] != float64(http.StatusForbidden) || !strings.HasSuffix(got["type"].(string), "/legal-acceptance-overdue") { //nolint:forcetypeassert // a problem has one
		t.Errorf("not blocked: %v", got)
	}
	// Only 1.0 accepted, in time: the next deadline is 2.0's.
	covered := f.human("covered@example.com")
	_, err := f.DB.InsertLegalAcceptance(t.Context(), db.InsertLegalAcceptanceParams{
		Language: models.LegalPortuguese, ActorID: covered.ID, DocumentID: late.ID, ContentHash: "hash", Source: models.LegalAcceptedAtSignUp,
	})
	api.Must(t, "accept 1.0", err)
	if at := due(covered.Actor); at == nil || !at.Equal(next.EffectiveAt) {
		t.Errorf("got %v, want 2.0's date", at)
	}
	if got := asks(covered, anything); got["items"] == nil {
		t.Errorf("blocked before the deadline: %v", got)
	}
	mine := covered.Call(http.MethodGet, "/me/legal-documents", nil).Read[models.MyLegalDocuments](http.StatusOK)
	if mine.Blocked || len(mine.Items) != 1 || mine.Items[0].CurrentVersion.String() != "2.0" || mine.Items[0].AcceptedVersion.String() != "1.0" || !mine.Items[0].NeedsAcceptance {
		t.Errorf("got %+v", mine)
	}
	f.accept(f.user.Client, "2.0")
	if at := due(f.user.Actor); at != nil {
		t.Errorf("2.0 covers 1.0, still due %v", at)
	}
	if got := asks(f.user, anything); got["items"] == nil {
		t.Errorf("still blocked after accepting: %v", got)
	}

	if at := due(f.Service(t, f.project.ID)); at != nil {
		t.Errorf("a service has nothing to accept: %v", at)
	}
	f.inEffectIn(nil, 1, -day)
	if due(f.owner.Actor) == nil {
		t.Error("a platform account accepts the platform's")
	}
	_, err = f.DB.GivePlatformRole(t.Context(), db.GivePlatformRoleParams{ActorID: f.owner.ID, Role: models.PlatformRoleSuperAdmin})
	api.Must(t, "super admin", err)
	if at := due(f.owner.Actor); at != nil {
		t.Errorf("a super admin has nothing to accept: %v", at)
	}
}
