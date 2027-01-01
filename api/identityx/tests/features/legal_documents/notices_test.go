package legal_documents_test

import (
	"context"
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

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

// notices are the ones that wait to be sent.
func (f *fixture) notices() []models.LegalNoticeJob {
	f.T.Helper()
	return jobstest.Args[models.LegalNoticeJob](f.T, f.Jobs.Take(), "legal_notice.send")
}

// send runs the job of a notice, as the queue does.
func (f *fixture) send(notice models.LegalNoticeJob) {
	f.T.Helper()
	if got := f.Jobs.Run(f.T, "legal_notice.send", notice); got != jobs.Done {
		f.T.Fatalf("send the notice: %s", got)
	}
}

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

func (f *fixture) deactivate(who *api.Person) {
	f.T.Helper()
	who.Call(http.MethodPost, "/auth/deactivate", api.Object{}).Is(http.StatusNoContent)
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

func TestAnnouncingAMajor(t *testing.T) {
	f := newFixture(t)
	other, gone, deleted := f.human("other@example.com"), f.human("gone@example.com"), f.human("deleted@example.com")
	f.deactivate(gone)
	f.Exec(`UPDATE actors SET deleted_at = NOW() WHERE id = $1`, deleted.ID)
	f.Exec(`UPDATE actors SET email = 'robot@example.com' WHERE id = $1`, f.Service(t, f.project.ID).ID)
	before := f.Database.Count(t, `notifications`)

	doc := f.publish(f.major("# Rules\n\nBe **nice**.<script>alert(1)</script>"))
	for _, person := range []*api.Person{f.user, other} {
		list := f.told(person, models.NotificationLegalPublished)
		if len(list) != 1 || *list[0].ReferenceID != doc.ID || !strings.Contains(string(list[0].Payload), `"1.0"`) {
			t.Errorf("in-app: %+v", list)
		}
	}
	if n := f.Database.Count(t, `notifications`) - before; n != 2 {
		t.Errorf("want only the active people of the project notified, got %d", n)
	}

	// Somebody leaves between the publication and the email, and somebody comes.
	late := f.human("late@example.com")
	f.deactivate(other)
	notices := f.notices()
	if len(notices) != 1 {
		t.Fatalf("queued %+v", notices)
	}
	f.send(notices[0])
	message := f.Mail.One(t)
	if message.Subject != "Changes to our Terms of Service" || !strings.Contains(message.HTML, "<strong>nice</strong>") || strings.Contains(message.HTML, "<script>") {
		t.Errorf("got %q\n%s", message.Subject, message.HTML)
	}
	f.wantEmailed("the announcement", "user@example.com")

	// The queue delivers again, before and after the notice is closed.
	f.send(notices[0])
	f.Exec(`UPDATE legal_notices SET finished_at = NULL`)
	f.send(notices[0])
	f.wantEmailed("delivered again")
	if n := f.Database.Count(t, `legal_notice_recipients WHERE actor_id = $1`, late.ID); n != 0 {
		t.Error("who signs up later accepts the new version at once, and isn't told about it")
	}
	if got := f.Jobs.Run(t, "legal_notice.send", models.LegalNoticeJob{DocumentID: uuid.New(), Purpose: models.LegalAnnouncement}); got != jobs.Drop {
		t.Errorf("a notice that doesn't exist never will: %s", got)
	}
}

// meanwhile sends an email after something else happened.
type meanwhile struct {
	email.Sender

	happens func(to string)
}

func (m meanwhile) Send(ctx context.Context, msg email.Message) error {
	m.happens(msg.To[0])
	return m.Sender.Send(ctx, msg)
}

func TestReminding(t *testing.T) {
	f := newFixture(t)
	accepted, paused := f.human("accepted@example.com"), f.human("paused@example.com")
	f.deactivate(paused)

	// Days are Brasilia's: five days ahead at any hour is due, the sixth isn't.
	y, mo, d := time.Now().Add(time.Hour).In(models.Brasilia).Date()
	inDays := func(n int) time.Duration {
		return time.Until(time.Date(y, mo, d+n, 23, 59, 0, 0, models.Brasilia))
	}
	soon := f.inEffectIn(&f.project.ID, 1, inDays(5))
	for slug, in := range map[string]time.Duration{"otherlegal": inDays(6), "pastlegal": -day} {
		project := f.Project(f.owner, nil, slug)
		f.User(project.ID, slug+"@example.com")
		f.inEffectIn(&project.ID, 1, in)
	}
	f.accept(accepted.Client, "1.0")
	before := f.Database.Count(t, `notifications`)
	f.Jobs.Take()
	f.RunJob(t, "legal_documents.daily")

	// Somebody accepts while the reminders are going out.
	racer := f.human("zz-racer@example.com")
	f.Exec(`INSERT INTO legal_notice_recipients (document_id, purpose, actor_id) VALUES ($1, 'reminder', $2)`, soon.ID, racer.ID)
	f.Exec(`UPDATE legal_notice_recipients SET next_attempt_at = NOW() - INTERVAL '1 hour' WHERE actor_id = $1`, f.user.ID)
	f.LegalDocuments.Email = meanwhile{f.LegalDocuments.Email, func(to string) {
		if to == *f.user.Email {
			f.accept(racer.Client, "1.0")
		}
	}}
	notices := f.notices()
	if len(notices) != 1 || notices[0].DocumentID != soon.ID || notices[0].Purpose != models.LegalReminder {
		t.Fatalf("reminders for %+v", notices)
	}
	f.send(notices[0])
	if got := f.Mail.One(t).Subject; got != "Please accept our Terms of Service" {
		t.Errorf("the reminder's subject is %q", got)
	}
	f.wantEmailed("the reminder", "user@example.com")
	if n := f.Database.Count(t, `notifications`) - before; n != 0 {
		t.Errorf("a reminder is an email only, got %d notifications", n)
	}

	// The next days, and a redelivery, repeat nothing.
	f.RunJob(t, "legal_documents.daily")
	f.send(notices[0])
	f.Jobs.Work(t)
	f.wantEmailed("the next day")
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

func TestWithdrawingAMajor(t *testing.T) {
	f := newFixture(t)
	v1 := f.publish(f.major("one"))
	f.accept(f.user.Client, "1.0")
	f.publish(f.major("two"))
	f.publish(revision("two and a bit"))
	early := f.human("early@example.com")
	f.accept(early.Client, "2.1")

	f.user.Call(http.MethodPost, f.terms+"/versions/2.0:withdraw", nil).Problem(http.StatusForbidden, "insufficient-role")
	f.owner.Call(http.MethodPost, f.terms+"/versions/2.0:withdraw", nil).Is(http.StatusOK)
	for _, version := range []string{"2.0", "2.1"} { // its revision went with it
		f.owner.Call(http.MethodPost, f.terms+"/versions/"+version+":withdraw", nil).Problem(http.StatusConflict, "legal-document-withdrawn")
	}
	if got := f.version("").Read[models.LegalDocument](http.StatusOK); got.ID != v1.ID {
		t.Fatalf("the current version: %+v", got)
	}
	if old := f.version("2.0").Read[models.LegalDocument](http.StatusOK); old.Content != "two" || old.WithdrawnAt == nil {
		t.Errorf("the withdrawn text stays public: %+v", old)
	}
	for _, person := range []*api.Person{f.user, early} { // who accepted 2.0 needn't go back to 1.0
		for _, item := range person.Call(http.MethodGet, "/me/legal-documents", nil).Read[models.MyLegalDocuments](http.StatusOK).Items {
			if item.NeedsAcceptance {
				t.Errorf("%s still has something to accept: %+v", *person.Email, item)
			}
		}
		if got := f.told(person, models.NotificationLegalWithdrawn); len(got) != 1 {
			t.Errorf("%s was told %d times", *person.Email, len(got))
		}
	}
	for _, n := range f.told(f.user, models.NotificationLegalPublished) {
		if withdrawn := strings.Contains(string(n.Payload), `"withdrawn"`); withdrawn != (*n.ReferenceID != v1.ID) {
			t.Errorf("the notification of %s: %s", n.ReferenceID, n.Payload)
		}
	}

	// Its emails never leave; 1.0's do.
	f.Jobs.Work(t)
	f.wantEmailed("both announcements", "user@example.com")

	// Its number is spent, and a revision continues what is current.
	if v := f.publish(revision("one and a bit")).Version.String(); v != "1.1" {
		t.Errorf("the next revision is %s", v)
	}
	if v := f.publish(f.major("three")).Version.String(); v != "3.0" {
		t.Errorf("the next major is %s", v)
	}

	other := f.Project(f.owner, nil, "ineffect")
	f.inEffectIn(&other.ID, 1, -time.Hour)
	f.owner.Call(http.MethodPost, api.ProjectPath(other, "/legal-documents/terms/versions/1.0:withdraw"), nil).Problem(http.StatusConflict, "legal-document-in-effect")
	f.unchangeable(`UPDATE legal_documents SET withdrawn_at = NULL`, `UPDATE legal_documents SET withdrawn_at = NOW() WHERE project_id = '`+other.ID.String()+`'`)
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
