package legal_documents_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/jobs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// inbox is a mocked mail server: what it accepted, and who it refuses.
type inbox struct {
	email.Sender

	mu     sync.Mutex
	sent   []email.Message
	refuse map[string]bool
	before func(to string) // runs while a message is being sent
}

func newInbox(t *testing.T) *inbox {
	t.Helper()
	in := &inbox{Sender: mock.Mock[email.Sender](mock.NewMockController(t)), refuse: map[string]bool{}}
	_ = mock.When(in.Send(mock.AnyContext(), mock.Any[email.Message]())).ThenAnswer(func(args []any) []any {
		msg := args[1].(email.Message)
		if in.before != nil {
			in.before(msg.To[0])
		}
		in.mu.Lock()
		defer in.mu.Unlock()
		if in.refuse[msg.To[0]] {
			return []any{errors.New("mailbox unavailable")}
		}
		in.sent = append(in.sent, msg)
		return []any{nil}
	})
	return in
}

// to is who got an email since the last call, sorted.
func (in *inbox) to() []string {
	in.mu.Lock()
	defer in.mu.Unlock()
	out := make([]string, 0, len(in.sent))
	for _, msg := range in.sent {
		out = append(out, msg.To...)
	}
	in.sent = nil
	slices.Sort(out)
	return out
}

// mailer runs the jobs about legal documents, with its mail going to in.
func (f *fixture) mailer(in *inbox) jobs.Deps {
	return jobs.Deps{Legal: f.ops, Email: in, Jobs: f.queue, AppName: "IdentityX", AppURL: "https://idx.test"}
}

// deliver runs the queued notices until none is left, making every retry due.
func (f *fixture) deliver(t *testing.T, m jobs.Deps) {
	t.Helper()
	for range 30 {
		notices := f.queue.take()
		if len(notices) == 0 {
			return
		}
		for _, notice := range notices {
			must(t, "send notice", f.work(t, m, notice))
		}
		f.Exec(`UPDATE legal_notice_recipients SET next_attempt_at = NOW() WHERE status = 'pending'`)
	}
	t.Fatal("the notices never finish")
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	must(t, sql, f.Pool.QueryRow(t.Context(), sql, args...).Scan(&n))
	return n
}

func (f *fixture) notifications(t *testing.T, actor *models.Actor, kind string) []models.Notification {
	t.Helper()
	list, err := f.DB.ListNotificationsForActor(t.Context(), sqlc.ListNotificationsForActorParams{ActorID: actor.ID, UnreadOnly: false, Kind: &kind, Lim: 100, Off: 0})
	must(t, "notifications", err)
	return list
}

// inEffectIn stores a major that takes effect in d, which publishing would
// refuse for being too soon.
func (f *fixture) inEffectIn(t *testing.T, projectID *uuid.UUID, major int, d time.Duration) *models.LegalDocument {
	t.Helper()
	doc, err := f.DB.InsertLegalDocument(t.Context(), sqlc.InsertLegalDocumentParams{
		Kind:        models.LegalTerms,
		ProjectID:   projectID,
		Major:       major,
		Change:      models.LegalMajor,
		Summary:     "Changed.",
		Content:     "Text",
		ContentHash: "hash",
		EffectiveAt: time.Now().Add(d),
	})
	must(t, "publish", err)
	return doc
}

const day = 24 * time.Hour

func TestOnlyTheOwnerPublishesAMajorRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	admin := f.Actor("admin@example.com")
	must(t, "add admin", f.DB.AddProjectMember(ctx, sqlc.AddProjectMemberParams{
		ProjectID: f.project.ID,
		ActorID:   admin.ID,
		Role:      models.ProjectRoleAdmin,
		Metadata:  json.RawMessage(`{}`),
	}))
	publish := func(ctx context.Context, change models.LegalChange, content string, affected *int) error {
		_, err := f.ops.PublishProjectLegalDocument(ctx, testseed.Caller(ctx), models.PublishLegalDocumentInput{
			ProjectID: f.project.ID, Kind: models.LegalTerms, Change: change, Summary: "Changed.", Content: content, AffectedUsers: affected,
		})
		return err
	}
	apiKey := models.WithIdentity(ctx, &models.Identity{
		Sub: models.Subject{ID: f.owner.ID, Type: models.HumanActorType}, Cred: models.Credential{Type: models.APIKeyCredentialType},
	})

	wantErr(t, "an admin's major", publish(as(ctx, admin), models.LegalMajor, "one", new(1)), libauthz.ErrInsufficientRole)
	wantErr(t, "the owner's API key", publish(apiKey, models.LegalMajor, "one", new(1)), errs.ErrHumanOnly)
	for name, affected := range map[string]*int{"no number": nil, "a wrong number": new(7)} {
		mismatch, ok := errors.AsType[*errs.LegalAffectedUsersMismatchError](publish(as(ctx, f.owner), models.LegalMajor, "one", affected))
		if !ok || mismatch.AffectedUsers != 1 {
			t.Errorf("%s: %+v", name, mismatch)
		}
	}
	if n := f.count(t, `SELECT (SELECT count(*) FROM legal_documents) + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM legal_notices)`); n != 0 {
		t.Fatalf("a refused major left %d rows", n)
	}
	must(t, "the owner's major", publish(as(ctx, f.owner), models.LegalMajor, "one", new(1)))
	must(t, "an admin's revision", publish(as(ctx, admin), models.LegalRevision, "one and a bit", nil))
	must(t, "an API key's revision", publish(apiKey, models.LegalRevision, "one and a half", nil))

	// An organization's project is its owner's, whoever created it.
	boss := f.Actor("boss@example.com")
	org := f.Org(boss, "legal-org")
	f.Exec(`UPDATE projects SET organization_id = $1 WHERE id = $2`, org.ID, f.project.ID)
	wantErr(t, "who isn't the organization's owner", publish(as(ctx, f.owner), models.LegalMajor, "two", new(1)), libauthz.ErrInsufficientRole)
	must(t, "the organization's owner", publish(as(ctx, boss), models.LegalMajor, "two", new(1)))
}

func TestEffectiveDateRealDB(t *testing.T) {
	f := newFixture(t)
	publish := func(change models.LegalChange, content string, at time.Time) (*models.LegalDocument, error) {
		return f.ops.PublishProjectLegalDocument(as(t.Context(), f.owner), testseed.Caller(as(t.Context(), f.owner)), models.PublishLegalDocumentInput{
			ProjectID: f.project.ID, Kind: models.LegalTerms, Change: change, Summary: "Changed.", Content: content, AffectedUsers: new(1), EffectiveAt: &at,
		})
	}
	_, err := publish(models.LegalMajor, "one", time.Now().Add(29*day))
	wantErr(t, "29 days", err, errs.ErrLegalNoticeTooShort)
	want := time.Now().Add(45 * day).Truncate(time.Second)
	doc, err := publish(models.LegalMajor, "one", want)
	must(t, "45 days", err)
	if !doc.EffectiveAt.Equal(want) {
		t.Errorf("effective at %s, want %s", doc.EffectiveAt, want)
	}
	_, err = publish(models.LegalRevision, "two", want)
	wantErr(t, "a revision with a date", err, errs.ErrLegalRevisionEffectiveDate)
}

func TestAnnouncementRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	other := f.human("other@example.com")
	gone := f.human("gone@example.com")
	must(t, "deactivate", f.DB.DeactivateActor(ctx, gone.ID))
	deleted := f.human("deleted@example.com")
	f.Exec(`UPDATE actors SET deleted_at = NOW() WHERE id = $1`, deleted.ID)
	robot := new("robot@example.com")
	_, err := f.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
		ProjectID:  &f.project.ID,
		AuthMethod: models.APIKeyAuthMethod,
		Email:      robot,
		Type:       models.ServiceActorType,
	})
	must(t, "service", err)

	doc := f.publish(t, models.LegalMajor, "# Rules\n\nBe **nice**.<script>alert(1)</script>")
	for _, person := range []*models.Actor{f.user, other} {
		list := f.notifications(t, person, models.NotificationLegalPublished)
		if len(list) != 1 || *list[0].ReferenceID != doc.ID || !strings.Contains(string(list[0].Payload), `"version": "1.0"`) {
			t.Errorf("in-app: %+v", list)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM notifications`); n != 2 {
		t.Errorf("want only the active people of the project notified, got %d", n)
	}

	// Somebody leaves between the publication and the email.
	late := f.human("late@example.com")
	must(t, "deactivate", f.DB.DeactivateActor(ctx, other.ID))
	in := newInbox(t)
	m := f.mailer(in)
	notices := f.queue.take()
	if len(notices) != 1 {
		t.Fatalf("queued %+v", notices)
	}
	must(t, "send", f.work(t, m, notices[0]))
	message := in.sent[0]
	if got := in.to(); !slices.Equal(got, []string{"user@example.com"}) {
		t.Fatalf("emailed %v", got)
	}
	if message.Subject != "Changes to our Terms of Service" || !strings.Contains(message.Body, "<strong>nice</strong>") || strings.Contains(message.Body, "<script>") {
		t.Errorf("got %q\n%s", message.Subject, message.Body)
	}

	// The queue delivers again, before and after the notice is closed.
	must(t, "redelivery", f.work(t, m, notices[0]))
	f.Exec(`UPDATE legal_notices SET finished_at = NULL`)
	must(t, "redelivery", f.work(t, m, notices[0]))
	if got := in.to(); len(got) != 0 {
		t.Errorf("a redelivery emailed %v", got)
	}
	if n := f.count(t, `SELECT count(*) FROM legal_notice_recipients WHERE actor_id = $1`, late.ID); n != 0 {
		t.Error("who signs up later accepts the new version at once, and isn't told about it")
	}
	err = f.work(t, m, legal_documents.SendNoticeArgs{DocumentID: uuid.New(), Purpose: models.LegalAnnouncement})
	if !libjobs.IsPermanent(err) {
		t.Errorf("a notice that doesn't exist never will: %v", err)
	}
}

// Two deliveries of the job at once share the work.
func TestConcurrentNoticeWorkersRealDB(t *testing.T) {
	f := newFixture(t)
	const others = 40
	want := make([]string, 0, others+1)
	want = append(want, "user@example.com")
	for i := range others {
		address := "u" + strings.Repeat("x", i+1) + "@example.com"
		f.human(address)
		want = append(want, address)
	}
	slices.Sort(want)
	f.publish(t, models.LegalMajor, "one")
	notice := f.queue.take()[0]
	in := newInbox(t)
	var wg sync.WaitGroup
	for range 4 {
		m := f.mailer(in)
		wg.Go(func() {
			err := f.work(t, m, notice)
			if err != nil {
				t.Errorf("send: %v", err)
			}
		})
	}
	wg.Wait()
	f.deliver(t, f.mailer(in))
	if got := in.to(); !slices.Equal(got, want) {
		t.Errorf("want each of %d people emailed once, got %d emails", len(want), len(got))
	}
}

// A lost job message doesn't lose the notice.
func TestLostQueueMessageRealDB(t *testing.T) {
	f := newFixture(t)
	f.queue.err = errors.New("queue down")
	doc := f.publish(t, models.LegalMajor, "one")
	f.queue.err = nil
	must(t, "daily", f.ops.RunDaily(t.Context()))
	in := newInbox(t)
	f.deliver(t, f.mailer(in))
	if got := in.to(); !slices.Equal(got, []string{"user@example.com"}) {
		t.Errorf("%s: emailed %v", doc.Version, got)
	}
	must(t, "daily again", f.ops.RunDaily(t.Context()))
	if left := f.queue.take(); len(left) != 0 {
		t.Errorf("a finished notice was queued again: %+v", left)
	}
}

func TestFailedNoticesRealDB(t *testing.T) {
	f := newFixture(t)
	f.human("broken@example.com")
	f.human("zoe@example.com")
	f.publish(t, models.LegalMajor, "one")
	in := newInbox(t)
	in.refuse["broken@example.com"] = true
	m := f.mailer(in)

	must(t, "first run", f.work(t, m, f.queue.take()[0]))
	if got := in.to(); !slices.Equal(got, []string{"user@example.com", "zoe@example.com"}) {
		t.Fatalf("one bad address must not hold up the others: %v", got)
	}
	if f.queue.delay < 4*time.Minute || f.queue.delay > 5*time.Minute {
		t.Errorf("the retry waits its backoff, got %s", f.queue.delay)
	}
	if list := f.notifications(t, f.owner, models.NotificationLegalNoticeFailed); len(list) != 0 {
		t.Error("the publisher hears about failures once retrying is over")
	}
	f.Exec(`UPDATE legal_notice_recipients SET next_attempt_at = NOW()`)
	f.deliver(t, m)
	if got := in.to(); len(got) != 0 {
		t.Errorf("a retry sent again to %v", got)
	}
	list := f.notifications(t, f.owner, models.NotificationLegalNoticeFailed)
	if len(list) != 1 || !strings.Contains(string(list[0].Payload), `"failed": 1`) {
		t.Errorf("want one notification to the publisher, got %+v", list)
	}
	if n := f.count(t, `SELECT attempts FROM legal_notice_recipients WHERE status = 'failed'`); n != 8 {
		t.Errorf("gave up after %d attempts", n)
	}
}

func TestReminderRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	accepted := f.human("accepted@example.com")
	paused := f.human("paused@example.com")
	must(t, "deactivate", f.DB.DeactivateActor(ctx, paused.ID))

	// Days are Brasilia's: five days ahead at any hour is due, the sixth isn't.
	y, mo, d := time.Now().Add(time.Hour).In(models.Brasilia).Date()
	inDays := func(n int) time.Duration {
		return time.Until(time.Date(y, mo, d+n, 23, 59, 0, 0, models.Brasilia))
	}
	soon := f.inEffectIn(t, &f.project.ID, 1, inDays(5))
	otherProject := f.newProject(f.owner, "otherlegal")
	f.Actor("elsewhere@example.com", testseed.InProject(otherProject.ID))
	f.inEffectIn(t, &otherProject.ID, 1, inDays(6))
	past := f.newProject(f.owner, "pastlegal")
	f.Actor("past@example.com", testseed.InProject(past.ID))
	f.inEffectIn(t, &past.ID, 1, -day)
	f.accept(t, ctx, accepted, "1.0")

	in := newInbox(t)
	m := f.mailer(in)
	must(t, "daily", f.ops.RunDaily(ctx))
	// Somebody accepts while the reminders are going out.
	racer := f.human("zz-racer@example.com")
	f.Exec(`INSERT INTO legal_notice_recipients (document_id, purpose, actor_id) VALUES ($1, 'reminder', $2)`, soon.ID, racer.ID)
	in.before = func(to string) {
		if to == "user@example.com" {
			f.accept(t, ctx, racer, "1.0")
		}
	}
	f.Exec(`UPDATE legal_notice_recipients SET next_attempt_at = NOW() - INTERVAL '1 hour' WHERE actor_id = $1`, f.user.ID)
	notices := f.queue.take()
	if len(notices) != 1 || notices[0].DocumentID != soon.ID || notices[0].Purpose != models.LegalReminder {
		t.Fatalf("reminders for %+v", notices)
	}
	must(t, "send", f.work(t, m, notices[0]))
	if len(in.sent) != 1 || in.sent[0].Subject != "Please accept our Terms of Service" {
		t.Errorf("sent %+v", in.sent)
	}
	if got := in.to(); !slices.Equal(got, []string{"user@example.com"}) {
		t.Errorf("reminded %v", got)
	}
	if n := f.count(t, `SELECT count(*) FROM notifications`); n != 0 {
		t.Errorf("a reminder is an email only, got %d notifications", n)
	}

	// The next days, and a redelivery, repeat nothing.
	must(t, "daily again", f.ops.RunDaily(ctx))
	must(t, "redelivery", f.work(t, m, notices[0]))
	f.deliver(t, m)
	if got := in.to(); len(got) != 0 {
		t.Errorf("reminded twice: %v", got)
	}
}

func TestPlatformNoticesRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	admin := f.Actor("super@example.com")
	_, err := f.DB.GivePlatformRole(ctx, sqlc.GivePlatformRoleParams{ActorID: admin.ID, Role: models.PlatformRoleSuperAdmin})
	must(t, "super admin", err)
	in := newInbox(t)
	m := f.mailer(in)
	sync := func(docs ...legal_documents.PlatformDocument) {
		t.Helper()
		must(t, "boot", f.ops.SyncPlatformDocumentsWith(ctx, docs))
	}

	// v1 of both: in-app only.
	sync(platformDoc(t, models.LegalTerms, "1.0", "major", false, "terms"), platformDoc(t, models.LegalPrivacyPolicy, "1.0", "major", false, "policy"))
	if got := f.queue.take(); len(got) != 0 {
		t.Errorf("v1 is announced by email: %+v", got)
	}
	for _, person := range []*models.Actor{f.owner, admin} {
		if got := f.notifications(t, person, models.NotificationLegalPublished); len(got) != 2 {
			t.Errorf("want both documents in-app, got %+v", got)
		}
	}
	if got := f.notifications(t, f.user, models.NotificationLegalPublished); len(got) != 0 {
		t.Error("a project's user isn't the platform's")
	}

	// v2 by email too, to super admins as well.
	sync(platformDoc(t, models.LegalTerms, "2.0", "major", false, "new terms"))
	f.deliver(t, m)
	if got := in.to(); !slices.Equal(got, []string{"owner@example.com", "super@example.com"}) {
		t.Errorf("v2 went to %v", got)
	}

	// A withdrawn major stays gone, whatever file the next boot carries.
	_, err = f.ops.WithdrawPlatformLegalDocument(as(ctx, f.owner), models.LegalTerms, "2.0")
	wantErr(t, "somebody else", err, libauthz.ErrInsufficientRole)
	_, err = f.ops.WithdrawPlatformLegalDocument(as(ctx, admin), models.LegalTerms, "2.0")
	must(t, "withdraw", err)
	sync(platformDoc(t, models.LegalTerms, "2.0", "major", false, "new terms"))
	sync(platformDoc(t, models.LegalTerms, "2.1", "revision", false, "newer terms"))
	current, err := f.ops.GetPlatformLegalDocument(ctx, models.LegalTerms)
	if err != nil || current.Version.String() != "1.0" {
		t.Errorf("after the withdrawal: %+v, %v", current, err)
	}
	sync(platformDoc(t, models.LegalTerms, "3.0", "major", false, "newest terms"))
	current, err = f.ops.GetPlatformLegalDocument(ctx, models.LegalTerms)
	if err != nil || current.Version.String() != "3.0" {
		t.Errorf("the next major: %+v, %v", current, err)
	}
}

// v1 of a platform document is reminded of like any other, but never to a
// super admin, who has nothing to accept.
func TestPlatformReminderRealDB(t *testing.T) {
	f := newFixture(t)
	admin := f.Actor("super@example.com")
	_, err := f.DB.GivePlatformRole(t.Context(), sqlc.GivePlatformRoleParams{ActorID: admin.ID, Role: models.PlatformRoleSuperAdmin})
	must(t, "super admin", err)
	f.inEffectIn(t, nil, 1, 3*day)
	must(t, "daily", f.ops.RunDaily(t.Context()))
	in := newInbox(t)
	f.deliver(t, f.mailer(in))
	if got := in.to(); !slices.Equal(got, []string{"owner@example.com"}) {
		t.Errorf("reminded %v", got)
	}
}

func TestWithdrawalRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	v1 := f.publish(t, models.LegalMajor, "one")
	f.accept(t, ctx, f.user, "1.0")
	f.publish(t, models.LegalMajor, "two")
	f.publish(t, models.LegalRevision, "two and a bit")
	early := f.human("early@example.com")
	f.accept(t, ctx, early, "2.1")

	withdraw := func(actor *models.Actor, version string) error {
		_, err := f.ops.WithdrawProjectLegalDocument(as(ctx, actor), f.project.ID, models.LegalTerms, version)
		return err
	}
	wantErr(t, "a user", withdraw(f.user, "2.0"), libauthz.ErrInsufficientRole)
	must(t, "withdraw", withdraw(f.owner, "2.0"))
	wantErr(t, "again", withdraw(f.owner, "2.0"), errs.ErrLegalDocumentWithdrawn)
	wantErr(t, "its revision went with it", withdraw(f.owner, "2.1"), errs.ErrLegalDocumentWithdrawn)

	current, err := f.ops.GetProjectLegalDocument(ctx, f.project.ID, models.LegalTerms)
	if err != nil || current.ID != v1.ID {
		t.Fatalf("the current version: %+v, %v", current, err)
	}
	old, err := f.ops.GetProjectLegalDocumentVersion(ctx, f.project.ID, models.LegalTerms, "2.0")
	if err != nil || old.Content != "two" || old.WithdrawnAt == nil {
		t.Errorf("the withdrawn text stays public: %+v, %v", old, err)
	}
	// Who accepted 2.0 needn't go back to 1.0.
	for _, person := range []*models.Actor{f.user, early} {
		due, err := f.ops.AcceptanceDue(ctx, person)
		if err != nil || due != nil {
			t.Errorf("%s still has something to accept: %v, %v", *person.Email, due, err)
		}
		if got := f.notifications(t, person, models.NotificationLegalWithdrawn); len(got) != 1 {
			t.Errorf("%s was told %d times", *person.Email, len(got))
		}
	}
	for _, n := range f.notifications(t, f.user, models.NotificationLegalPublished) {
		if withdrawn := strings.Contains(string(n.Payload), `"status": "withdrawn"`); withdrawn != (*n.ReferenceID != v1.ID) {
			t.Errorf("the notification of %s: %s", n.ReferenceID, n.Payload)
		}
	}

	// Its emails never leave; 1.0's do.
	in := newInbox(t)
	f.deliver(t, f.mailer(in))
	if got := in.to(); !slices.Equal(got, []string{"user@example.com"}) {
		t.Errorf("emailed %v, want only 1.0's announcement", got)
	}

	// Its number is spent, and a revision continues what is current.
	if v := f.publish(t, models.LegalRevision, "one and a bit").Version.String(); v != "1.1" {
		t.Errorf("the next revision is %s", v)
	}
	if v := f.publish(t, models.LegalMajor, "three").Version.String(); v != "3.0" {
		t.Errorf("the next major is %s", v)
	}

	_, err = f.Pool.Exec(ctx, `UPDATE legal_documents SET withdrawn_at = NULL`)
	if err == nil {
		t.Error("a withdrawal can't be undone")
	}
	other := f.newProject(f.owner, "ineffect")
	f.inEffectIn(t, &other.ID, 1, -time.Hour)
	_, err = f.ops.WithdrawProjectLegalDocument(as(ctx, f.owner), other.ID, models.LegalTerms, "1.0")
	wantErr(t, "a major in effect", err, errs.ErrLegalDocumentInEffect)
	_, err = f.Pool.Exec(ctx, `UPDATE legal_documents SET withdrawn_at = NOW() WHERE project_id = $1`, other.ID)
	if err == nil {
		t.Error("the database must refuse to withdraw a major in effect")
	}
}

func (f *fixture) save(t *testing.T, content string) *models.LegalDraft {
	t.Helper()
	draft, err := f.ops.SaveProjectLegalDraft(as(t.Context(), f.owner), models.SaveLegalDraftInput{
		ProjectID: f.project.ID, Kind: models.LegalTerms, Change: models.LegalMajor, Summary: new("Changed."), Content: content,
	})
	must(t, "save", err)
	return draft
}

func (f *fixture) schedule(actor *models.Actor, hash, on string, affected *int) (*models.LegalDraft, error) {
	return f.ops.ScheduleProjectLegalDraft(as(context.Background(), actor), testseed.Caller(as(context.Background(), actor)), models.ScheduleLegalDraftInput{
		ProjectID: f.project.ID, Kind: models.LegalTerms, PublishOn: on, Hash: hash, AffectedUsers: affected,
	})
}

func (f *fixture) draft(t *testing.T) *models.LegalDraft {
	t.Helper()
	draft, err := f.ops.GetProjectLegalDraft(as(t.Context(), f.owner), f.project.ID, models.LegalTerms)
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	must(t, "get draft", err)
	return draft
}

func inBrasilia(days int) string {
	return time.Now().In(models.Brasilia).AddDate(0, 0, days).Format(time.DateOnly)
}

func TestDraftsRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	admin := f.Actor("admin@example.com")
	must(t, "add admin", f.DB.AddProjectMember(ctx, sqlc.AddProjectMemberParams{
		ProjectID: f.project.ID,
		ActorID:   admin.ID,
		Role:      models.ProjectRoleAdmin,
		Metadata:  json.RawMessage(`{}`),
	}))
	draft := f.save(t, "one")
	edited := f.save(t, "one, edited")
	if edited.Hash == draft.Hash || f.draft(t).Content != "one, edited" {
		t.Fatalf("editing: %+v", edited)
	}
	_, err := f.ops.GetProjectLegalDraft(as(ctx, f.user), f.project.ID, models.LegalTerms)
	wantErr(t, "a user reads the draft", err, libauthz.ErrInsufficientRole)
	_, err = f.ops.GetProjectLegalDocument(ctx, f.project.ID, models.LegalTerms)
	wantErr(t, "a draft isn't published", err, database.ErrNotFound)

	// Not soon: the daily run counts a day from an hour before it starts.
	soon := inBrasilia(2)
	_, err = f.schedule(f.owner, draft.Hash, soon, new(1))
	wantErr(t, "a draft that changed since", err, errs.ErrLegalDraftChanged)
	_, err = f.schedule(admin, edited.Hash, soon, new(1))
	wantErr(t, "an admin schedules a major", err, libauthz.ErrInsufficientRole)
	for _, on := range []string{inBrasilia(0), "2020-01-01", "soon"} {
		_, err = f.schedule(f.owner, edited.Hash, on, new(1))
		wantErr(t, "on "+on, err, errs.ErrInvalidLegalPublishDay)
	}
	_, err = f.schedule(f.owner, edited.Hash, soon, new(5))
	if _, ok := errors.AsType[*errs.LegalAffectedUsersMismatchError](err); !ok {
		t.Errorf("a wrong number: %v", err)
	}
	scheduled, err := f.schedule(f.owner, edited.Hash, soon, new(1))
	if err != nil || scheduled.PublishOn == nil || *scheduled.PublishOn != soon {
		t.Fatalf("schedule: %+v, %v", scheduled, err)
	}
	must(t, "daily, a day early", f.ops.RunDaily(ctx))
	if f.draft(t).PublishOn == nil {
		t.Error("it's not its day yet")
	}

	// Any edit takes back what the owner approved.
	if again := f.save(t, "one, by an admin"); again.PublishOn != nil {
		t.Error("an edited draft must come off its schedule")
	}
	again := f.draft(t)
	_, err = f.schedule(f.owner, again.Hash, soon, new(1))
	must(t, "schedule again", err)
	off, err := f.ops.UnscheduleProjectLegalDraft(as(ctx, admin), f.project.ID, models.LegalTerms)
	if err != nil || off.PublishOn != nil {
		t.Errorf("unschedule: %+v, %v", off, err)
	}
	must(t, "delete", f.ops.DeleteProjectLegalDraft(as(ctx, admin), f.project.ID, models.LegalTerms))
	wantErr(t, "delete again", f.ops.DeleteProjectLegalDraft(as(ctx, admin), f.project.ID, models.LegalTerms), database.ErrNotFound)
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action LIKE 'legal_draft.%' AND outcome = 'success'`); n != 7 {
		t.Errorf("want 7 audit entries (3 saved, 2 scheduled, 1 unscheduled, 1 deleted), got %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'legal_draft.scheduled' AND outcome = 'failure'`); n != 3 {
		t.Errorf("want an entry for each of the 3 refused schedules, got %d", n)
	}
}

func TestScheduledDraftIsPublishedRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	draft := f.save(t, "one")
	_, err := f.schedule(f.owner, draft.Hash, inBrasilia(1), new(1))
	must(t, "schedule", err)
	f.human("since@example.com")
	f.Exec(`UPDATE legal_document_drafts SET publish_at = NOW()`)

	var wg sync.WaitGroup
	for range 4 { // the job can run more than once at a time
		ops := f.newOps()
		wg.Go(func() {
			err := ops.RunDaily(ctx)
			if err != nil {
				t.Errorf("daily: %v", err)
			}
		})
	}
	wg.Wait()
	doc, err := f.ops.GetProjectLegalDocument(ctx, f.project.ID, models.LegalTerms)
	must(t, "published", err)
	if doc.Version.String() != "1.0" || time.Until(doc.EffectiveAt) < 29*day || f.draft(t) != nil {
		t.Errorf("got %+v, draft %+v", doc, f.draft(t))
	}
	if n := f.count(t, `SELECT count(*) FROM legal_documents`); n != 1 {
		t.Errorf("published %d times", n)
	}
	var kind, after string
	must(t, "audit", f.Pool.QueryRow(ctx, `SELECT actor_kind, after::text FROM audit_log WHERE action = 'legal_document.published'`).Scan(&kind, &after))
	if kind != "system" || !strings.Contains(after, f.owner.ID.String()) {
		t.Errorf("the entry names the job and who scheduled it: %s %s", kind, after)
	}
	in := newInbox(t)
	f.deliver(t, f.mailer(in))
	if got := in.to(); !slices.Equal(got, []string{"since@example.com", "user@example.com"}) {
		t.Errorf("emailed %v", got)
	}
}

// A schedule is only as good as whoever made it, on the day.
func TestScheduledDraftIsRefusedRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	draft := f.save(t, "one")
	_, err := f.schedule(f.owner, draft.Hash, inBrasilia(1), new(1))
	must(t, "schedule", err)
	heir := f.Actor("heir@example.com")
	f.Exec(`UPDATE projects SET owner_id = $1`, heir.ID)
	f.Exec(`UPDATE legal_document_drafts SET publish_at = NOW()`)
	must(t, "daily", f.ops.RunDaily(ctx))
	must(t, "daily again", f.ops.RunDaily(ctx))

	_, err = f.ops.GetProjectLegalDocument(ctx, f.project.ID, models.LegalTerms)
	wantErr(t, "published for a former owner", err, database.ErrNotFound)
	kept, err := f.DB.GetLegalDraft(ctx, sqlc.GetLegalDraftParams{ProjectID: f.project.ID, Kind: models.LegalTerms})
	if err != nil || kept.PublishOn != nil {
		t.Errorf("the draft stays, unscheduled: %+v, %v", kept, err)
	}
	list := f.notifications(t, heir, models.NotificationLegalUnscheduled)
	if len(list) != 1 || !strings.Contains(string(list[0].Payload), "not_allowed") {
		t.Errorf("the owner is told once: %+v", list)
	}
}

func TestPublishingUsesUpTheDraftRealDB(t *testing.T) {
	f := newFixture(t)
	f.save(t, "one")
	f.publish(t, models.LegalMajor, "something else")
	if f.draft(t) == nil {
		t.Fatal("publishing another text must keep the draft")
	}
	f.publish(t, models.LegalMajor, "one")
	if f.draft(t) != nil {
		t.Error("a published draft is done")
	}
}

func TestLegalTestEmailRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	wantErr(t, "no draft", f.ops.SendProjectLegalTestEmail(as(ctx, f.owner), testseed.Caller(as(ctx, f.owner)), f.project.ID, models.LegalTerms), database.ErrNotFound)
	f.save(t, "Be **nice**.")
	apiKey := models.WithIdentity(ctx, &models.Identity{Sub: models.Subject{ID: f.owner.ID, Type: models.HumanActorType}, Cred: models.Credential{Type: models.APIKeyCredentialType}})
	wantErr(t, "an API key", f.ops.SendProjectLegalTestEmail(apiKey, testseed.Caller(apiKey), f.project.ID, models.LegalTerms), errs.ErrHumanOnly)
	wantErr(t, "a user", f.ops.SendProjectLegalTestEmail(as(ctx, f.user), testseed.Caller(as(ctx, f.user)), f.project.ID, models.LegalTerms), libauthz.ErrInsufficientRole)
	must(t, "test email", f.ops.SendProjectLegalTestEmail(as(ctx, f.owner), testseed.Caller(as(ctx, f.owner)), f.project.ID, models.LegalTerms))

	in := newInbox(t)
	m := f.mailer(in)
	args := f.queue.jobs[0].(legal_documents.SendTestEmailArgs)
	must(t, "send", f.work(t, m, args))
	message := in.sent[0]
	if got := in.to(); !slices.Equal(got, []string{"owner@example.com"}) {
		t.Fatalf("sent to %v", got)
	}
	if message.Subject != "[TEST] Changes to our Terms of Service" || !strings.Contains(message.Body, "TEST: only you received this") || !strings.Contains(message.Body, "<strong>nice</strong>") {
		t.Errorf("got %q\n%s", message.Subject, message.Body)
	}
	if n := f.count(t, `SELECT (SELECT count(*) FROM legal_documents) + (SELECT count(*) FROM notifications)`); n != 0 {
		t.Error("a test publishes nothing")
	}
	must(t, "delete", f.ops.DeleteProjectLegalDraft(as(ctx, f.owner), f.project.ID, models.LegalTerms))
	err := f.work(t, m, args)
	if !libjobs.IsPermanent(err) {
		t.Errorf("a deleted draft isn't worth retrying: %v", err)
	}

	// The platform's is the file in the repo, still a draft.
	wantErr(t, "not a platform admin", f.ops.SendPlatformLegalTestEmail(as(ctx, f.owner), testseed.Caller(as(ctx, f.owner)), models.LegalTerms), libauthz.ErrInsufficientRole)
	_, err = f.DB.GivePlatformRole(ctx, sqlc.GivePlatformRoleParams{ActorID: f.owner.ID, Role: models.PlatformRoleAdmin})
	must(t, "admin", err)
	f.queue.take()
	must(t, "platform test", f.ops.SendPlatformLegalTestEmail(as(ctx, f.owner), testseed.Caller(as(ctx, f.owner)), models.LegalPrivacyPolicy))
	must(t, "send", f.work(t, m, f.queue.jobs[0].(legal_documents.SendTestEmailArgs)))
	if in.sent[0].Subject != "[TEST] Changes to our Privacy Policy" || !strings.Contains(in.sent[0].Body, "idx.test") {
		t.Errorf("got %+v", in.sent[0])
	}
}

func TestLegalStatsRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.publish(t, models.LegalMajor, "one")
	first := f.human("first@example.com")
	f.accept(t, ctx, first, "1.0")
	f.publish(t, models.LegalRevision, "one and a bit")
	f.publish(t, models.LegalMajor, "two")
	second := f.human("second@example.com")
	f.accept(t, ctx, second, "2.0")
	left := f.human("left@example.com")
	f.accept(t, ctx, left, "2.0")
	must(t, "deactivate", f.DB.DeactivateActor(ctx, left.ID))

	// Three are active: one accepted nothing, one only 1.0, one 2.0.
	stats, err := f.ops.GetProjectLegalStats(as(ctx, f.owner), f.project.ID, models.LegalTerms)
	must(t, "stats", err)
	got := map[string][2]int{}
	for _, v := range stats.Versions {
		got[v.Version.String()] = [2]int{v.Accepted, v.Pending}
	}
	if stats.ActiveUsers != 3 || got["2.0"] != [2]int{1, 2} || got["1.1"] != [2]int{2, 1} || got["1.0"] != [2]int{2, 1} {
		t.Errorf("got %d active, %v", stats.ActiveUsers, got)
	}
	_, err = f.ops.GetProjectLegalStats(as(ctx, f.user), f.project.ID, models.LegalTerms)
	wantErr(t, "a user", err, libauthz.ErrInsufficientRole)
	_, err = f.ops.WithdrawProjectLegalDocument(as(ctx, f.owner), f.project.ID, models.LegalTerms, "2.0")
	must(t, "withdraw", err)
	stats, err = f.ops.GetProjectLegalStats(as(ctx, f.owner), f.project.ID, models.LegalTerms)
	if err != nil || stats.Versions[0].Pending != 0 || stats.Versions[0].WithdrawnAt == nil {
		t.Errorf("nobody has to accept a withdrawn version: %+v, %v", stats, err)
	}
	_, err = f.ops.GetPlatformLegalStats(as(ctx, f.owner), models.LegalTerms)
	wantErr(t, "the platform's numbers", err, libauthz.ErrInsufficientRole)
}

func TestAcceptancesExportRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.publish(t, models.LegalMajor, "one")
	f.accept(t, ctx, f.user, "1.0")
	formula := f.human("=cmd@example.com")
	f.accept(t, ctx, formula, "1.0")
	_, err := f.ops.ExportProjectLegalAcceptances(as(ctx, f.user), f.project.ID, models.LegalTerms)
	wantErr(t, "a user", err, libauthz.ErrInsufficientRole)
	raw, err := f.ops.ExportProjectLegalAcceptances(as(ctx, f.owner), f.project.ID, models.LegalTerms)
	must(t, "export", err)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 || lines[0] != "acceptance_id,user_id,email,document,version,language,content_hash,source,accepted_at" ||
		!strings.Contains(lines[1], ",'=cmd@example.com,terms,1.0,") || !strings.Contains(lines[2], f.user.ID.String()+",user@example.com,terms,1.0,") {
		t.Errorf("got\n%s", raw)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'legal_document.acceptances_exported' AND project_id = $1`, f.project.ID); n != 1 {
		t.Errorf("want the export in the audit log, got %d entries", n)
	}
}

// A person's standing decides who is reminded, blocked and counted.
func TestStandingRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	late := f.inEffectIn(t, &f.project.ID, 1, -day)
	next := f.inEffectIn(t, &f.project.ID, 2, 10*day)
	due := func(actor *models.Actor) *time.Time {
		t.Helper()
		at, err := f.ops.AcceptanceDue(ctx, actor)
		must(t, "due", err)
		return at
	}
	if at := due(f.user); at == nil || !at.Equal(late.EffectiveAt) {
		t.Errorf("the first missed deadline counts, got %v", at)
	}
	must(t, "switch off", f.ops.CheckAccess(ctx, f.user.ID))
	f.ops.Required = true
	overdue, ok := errors.AsType[*errs.LegalAcceptanceOverdueError](f.ops.CheckAccess(ctx, f.user.ID))
	if !ok || !slices.Equal(overdue.Documents, []string{"terms"}) {
		t.Errorf("got %+v", overdue)
	}
	// Only 1.0 accepted, in time: the next deadline is 2.0's.
	covered := f.human("covered@example.com")
	_, err := f.DB.InsertLegalAcceptance(ctx, sqlc.InsertLegalAcceptanceParams{Language: models.LegalPortuguese, ActorID: covered.ID, DocumentID: late.ID, ContentHash: "hash", Source: models.LegalAcceptedAtSignUp})
	must(t, "accept 1.0", err)
	if at := due(covered); at == nil || !at.Equal(next.EffectiveAt) {
		t.Errorf("got %v, want 2.0's date", at)
	}
	must(t, "not blocked before it", f.ops.CheckAccess(ctx, covered.ID))
	mine, err := f.ops.GetMyLegalDocuments(as(ctx, covered), testseed.Caller(as(ctx, covered)))
	must(t, "status", err)
	if mine.Blocked || len(mine.Items) != 1 || mine.Items[0].CurrentVersion.String() != "2.0" || mine.Items[0].AcceptedVersion.String() != "1.0" || !mine.Items[0].NeedsAcceptance {
		t.Errorf("got %+v", mine)
	}
	f.accept(t, ctx, f.user, "2.0")
	must(t, "accepting unblocks", f.ops.CheckAccess(ctx, f.user.ID))
	if at := due(f.user); at != nil {
		t.Errorf("2.0 covers 1.0, still due %v", at)
	}

	service := *f.user
	service.Type = models.ServiceActorType
	if at := due(&service); at != nil {
		t.Errorf("a service has nothing to accept: %v", at)
	}
	f.inEffectIn(t, nil, 1, -day)
	if due(f.owner) == nil {
		t.Error("a platform account accepts the platform's")
	}
	_, err = f.DB.GivePlatformRole(ctx, sqlc.GivePlatformRoleParams{ActorID: f.owner.ID, Role: models.PlatformRoleSuperAdmin})
	must(t, "super admin", err)
	if at := due(f.owner); at != nil {
		t.Errorf("a super admin has nothing to accept: %v", at)
	}
}
