package legal_documents_test

import (
	"net/http"
	"slices"
	"testing"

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
