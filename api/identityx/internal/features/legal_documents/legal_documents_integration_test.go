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
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/clientinfo"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/jobs"
	"IdentityX/internal/problems"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// queue is a mocked enqueuer and what went through it, from any goroutine.
type queue struct {
	libjobs.DelayedEnqueuer

	mu    sync.Mutex
	jobs  []libjobs.Job
	delay time.Duration // of the last delayed job
	err   error         // answered instead of queueing
}

func newQueue(t *testing.T) *queue {
	t.Helper()
	q := &queue{DelayedEnqueuer: mock.Mock[libjobs.DelayedEnqueuer](mock.NewMockController(t))}
	answer := func(args []any) []any {
		q.mu.Lock()
		defer q.mu.Unlock()
		if len(args) == 3 {
			q.delay = args[2].(time.Duration)
		}
		if q.err == nil {
			q.jobs = append(q.jobs, args[1].(libjobs.Job))
		}
		return []any{q.err}
	}
	_ = mock.When(q.Enqueue(mock.AnyContext(), mock.Any[libjobs.Job]())).ThenAnswer(answer)
	_ = mock.When(q.EnqueueAfter(mock.AnyContext(), mock.Any[libjobs.Job](), mock.Any[time.Duration]())).ThenAnswer(answer)
	return q
}

// take empties the queue and returns the notices that were in it.
func (q *queue) take() []legal_documents.SendNoticeArgs {
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []legal_documents.SendNoticeArgs
	for _, job := range q.jobs {
		if notice, ok := job.(legal_documents.SendNoticeArgs); ok {
			out = append(out, notice)
		}
	}
	q.jobs = nil
	return out
}

type fixture struct {
	pool    *pgxpool.Pool
	r       *testrepos.Repos
	ops     *legal_documents.Operations
	queue   *queue
	owner   *models.Actor // of the project; a platform account
	user    *models.Actor // of the project
	project *models.Project
}

func must(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	database.UseConstraints(problems.Constraints())
	f := &fixture{pool: testdb.Postgres(t, "../../../db/migrations"), queue: newQueue(t)}
	f.r = testrepos.New(sqlc.New(f.pool))
	f.ops = f.newOps()
	f.owner = f.human(t, "owner@example.com", nil)
	f.project = f.newProject(t, f.owner, "acmelegal")
	f.user = f.human(t, "user@example.com", &f.project.ID)
	return f
}

// newOps is one instance of the API over the shared database.
func (f *fixture) newOps() *legal_documents.Operations {
	return legal_documents.New(legal_documents.Deps{
		Legal: f.r.Legal, Projects: f.r.Projects, Actors: f.r.Actors, PlatformRoles: f.r.PlatformRoles,
		Authz:  authz.New(f.r.Organizations, f.r.Projects, f.r.PlatformRoles),
		Drafts: f.r.Legal, Notices: f.r.Legal, Hasher: testrepos.Hasher(), Audit: f.r.Audit(),
		Jobs: f.queue, Tx: database.NewPGXTxRunner(f.pool),
	})
}

func (f *fixture) human(t *testing.T, address string, projectID *uuid.UUID) *models.Actor {
	t.Helper()
	actor, err := f.r.Actors.Register(t.Context(), models.Actor{
		ProjectID: projectID, AuthMethod: models.PasswordAuthMethod, Email: &address, Type: models.HumanActorType, PasswordHash: new("x"),
	})
	must(t, "register "+address, err)
	return actor
}

func (f *fixture) newProject(t *testing.T, owner *models.Actor, slug string) *models.Project {
	t.Helper()
	project, err := f.r.Projects.Create(t.Context(), models.Project{OwnerID: owner.ID, Name: "Acme", BrandSlug: slug, Metadata: json.RawMessage(`{}`)})
	must(t, "create project", err)
	must(t, "add owner", f.r.Projects.AddMember(t.Context(), models.ProjectMember{
		ProjectID: project.ID, ActorID: owner.ID, Role: models.ProjectRoleOwner, Metadata: json.RawMessage(`{}`),
	}))
	return project
}

func as(ctx context.Context, actor *models.Actor) context.Context {
	return models.WithIdentity(ctx, &models.Identity{
		Sub:  models.Subject{ID: actor.ID, ProjectID: actor.ProjectID, Type: actor.Type},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
}

func (f *fixture) publish(t *testing.T, change models.LegalChange, content string) *models.LegalDocument {
	t.Helper()
	doc, err := f.tryPublish(t.Context(), change, content)
	must(t, "publish "+content, err)
	return doc
}

func (f *fixture) tryPublish(ctx context.Context, change models.LegalChange, content string) (*models.LegalDocument, error) {
	affected, err := f.r.Legal.CountActiveUsers(ctx, &f.project.ID)
	if err != nil {
		return nil, err
	}
	return f.ops.PublishProjectLegalDocument(as(ctx, f.owner), models.PublishLegalDocumentInput{
		ProjectID: f.project.ID, Kind: models.LegalTerms, Change: change, Summary: "Changed.", Content: content, AffectedUsers: &affected,
	})
}

func (f *fixture) accept(t *testing.T, ctx context.Context, actor *models.Actor, version string) *models.LegalAcceptance { //nolint:revive // t first, like every helper
	t.Helper()
	acceptance, err := f.ops.AcceptProjectLegalDocument(as(ctx, actor), f.project.ID, models.LegalTerms, version, nil)
	must(t, "accept "+version, err)
	return acceptance
}

func wantErr(t *testing.T, what string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestPublishingRulesRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	_, err := f.tryPublish(ctx, models.LegalRevision, "one")
	wantErr(t, "a first revision", err, errs.ErrFirstLegalVersionNotMajor)
	_, err = f.tryPublish(ctx, "", "one")
	wantErr(t, "no change type", err, errs.ErrInvalidLegalChange)
	_, err = f.tryPublish(ctx, models.LegalMajor, " \n")
	wantErr(t, "no text", err, errs.ErrLegalDocumentEmpty)

	v10 := f.publish(t, models.LegalMajor, "one")
	v11 := f.publish(t, models.LegalRevision, "one and a bit")
	_, err = f.tryPublish(ctx, models.LegalMajor, "one and a bit")
	wantErr(t, "the same text", err, errs.ErrLegalDocumentUnchanged)
	v20 := f.publish(t, models.LegalMajor, "two")

	if v10.Version.String() != "1.0" || v11.Version.String() != "1.1" || v20.Version.String() != "2.0" {
		t.Fatalf("got %s, %s, %s", v10.Version, v11.Version, v20.Version)
	}
	if days := time.Until(v10.EffectiveAt).Hours() / 24; days < 29.9 || days > 30.1 {
		t.Errorf("a major takes effect in 30 days, got %.1f", days)
	}
	if !v11.EffectiveAt.Equal(v10.EffectiveAt) {
		t.Errorf("a revision of a major to come applies with it: %s, not %s", v11.EffectiveAt, v10.EffectiveAt)
	}

	// Only majors tell anyone, even for a project without a domain.
	notices := f.queue.take()
	told := make([]uuid.UUID, 0, len(notices))
	for _, notice := range notices {
		told = append(told, notice.DocumentID)
	}
	if !slices.Equal(told, []uuid.UUID{v10.ID, v20.ID}) {
		t.Errorf("notices went out for %v", told)
	}

	// Every version stays, with its text.
	versions, err := f.ops.ListProjectLegalDocumentVersions(ctx, f.project.ID, models.LegalTerms)
	must(t, "list versions", err)
	if len(versions) != 3 || versions[0].ID != v20.ID || versions[2].ID != v10.ID || versions[2].Summary != "Changed." {
		t.Fatalf("got %+v", versions)
	}
	old, err := f.ops.GetProjectLegalDocumentVersion(ctx, f.project.ID, models.LegalTerms, "1.0")
	if err != nil || old.Content != "one" {
		t.Fatalf("the text of 1.0: %+v, %v", old, err)
	}
	current, err := f.ops.GetProjectLegalDocument(ctx, f.project.ID, models.LegalTerms)
	if err != nil || current.ID != v20.ID {
		t.Fatalf("the current version: %+v, %v", current, err)
	}

	// The other document and the platform's have versions of their own.
	_, err = f.ops.GetProjectLegalDocument(ctx, f.project.ID, models.LegalPrivacyPolicy)
	wantErr(t, "the privacy policy", err, database.ErrNotFound)
	_, err = f.ops.GetPlatformLegalDocument(ctx, models.LegalTerms)
	wantErr(t, "the platform's terms", err, database.ErrNotFound)

	_, err = f.ops.PublishProjectLegalDocument(as(ctx, f.user), models.PublishLegalDocumentInput{
		ProjectID: f.project.ID, Kind: models.LegalTerms, Change: models.LegalMajor, Summary: "x", Content: "mine",
	})
	if err == nil {
		t.Error("a plain user can't publish")
	}

	for _, sql := range []string{
		`UPDATE legal_documents SET content = 'rewritten' WHERE id = $1`,
		`UPDATE legal_documents SET effective_at = NOW() WHERE id = $1`,
		`DELETE FROM legal_documents WHERE id = $1`,
	} {
		_, err = f.pool.Exec(ctx, sql, v10.ID)
		if err == nil {
			t.Errorf("a published version is immutable, but this ran: %s", sql)
		}
	}
}

func TestConcurrentPublishingRealDB(t *testing.T) {
	f := newFixture(t)
	const n = 8
	var wg sync.WaitGroup
	failures := make(chan error, n)
	for i := range n {
		wg.Go(func() {
			_, err := f.tryPublish(t.Context(), models.LegalMajor, strings.Repeat("x", i+1))
			if err != nil {
				failures <- err
			}
		})
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Errorf("publish: %v", err)
	}
	versions, err := f.ops.ListProjectLegalDocumentVersions(t.Context(), f.project.ID, models.LegalTerms)
	must(t, "list", err)
	if len(versions) != n || versions[0].Version.String() != "8.0" {
		t.Fatalf("want 1.0 to 8.0, got %+v", versions)
	}
}

func TestAcceptingIsRefusedRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.publish(t, models.LegalMajor, "one")
	f.publish(t, models.LegalMajor, "two")
	f.publish(t, models.LegalRevision, "two and a bit")

	_, err := f.ops.AcceptProjectLegalDocument(as(ctx, f.user), f.project.ID, models.LegalTerms, "1.0", nil)
	outdated, ok := errors.AsType[*errs.LegalVersionOutdatedError](err)
	if !ok || outdated.CurrentVersion != "2.1" {
		t.Errorf("a stale major: %v", err)
	}
	_, err = f.ops.AcceptProjectLegalDocument(as(ctx, f.owner), f.project.ID, models.LegalTerms, "2.1", nil)
	wantErr(t, "somebody from outside the project", err, errs.ErrActorNotInProject)
	_, err = f.ops.AcceptPlatformLegalDocument(as(ctx, f.user), models.LegalTerms, "1.0", nil)
	wantErr(t, "a project user, on the platform's", err, errs.ErrActorNotInProject)
	service := *f.user
	service.Type = models.ServiceActorType
	_, err = f.ops.AcceptProjectLegalDocument(as(ctx, &service), f.project.ID, models.LegalTerms, "2.1", nil)
	wantErr(t, "a service", err, errs.ErrHumanOnly)

	list, err := f.ops.ListProjectLegalAcceptances(as(ctx, f.owner), f.project.ID, models.LegalTerms)
	if err != nil || len(list) != 0 {
		t.Errorf("a refused acceptance was recorded: %+v, %v", list, err)
	}
}

func TestAcceptanceRecordRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.publish(t, models.LegalMajor, "one")
	f.publish(t, models.LegalMajor, "two")
	f.publish(t, models.LegalRevision, "two and a bit")
	from := func(ip, agent string) context.Context {
		return clientinfo.With(ctx, clientinfo.Info{IP: &ip, UserAgent: &agent})
	}

	// A stale revision of the current major is recorded as it was shown.
	first := f.accept(t, from("203.0.113.7", "First/1.0"), f.user, "2.0")
	if first.Version.String() != "2.0" || first.Source != models.LegalAcceptedSignedIn || len(first.ContentHash) != 64 {
		t.Fatalf("got %+v", first)
	}
	covered, err := f.r.Legal.HasAcceptedMajor(ctx, f.user.ID, models.LegalTerms, &f.project.ID, 2)
	if err != nil || !covered {
		t.Errorf("2.0 covers 2.1: %v, %v", covered, err)
	}
	covered, err = f.r.Legal.HasAcceptedMajor(ctx, f.user.ID, models.LegalTerms, &f.project.ID, 3)
	if err != nil || covered {
		t.Errorf("2.0 doesn't cover 3.0: %v, %v", covered, err)
	}

	// Again, later and from elsewhere: the first record stands.
	again := f.accept(t, from("198.51.100.9", "Second/1.0"), f.user, "2.0")
	if again.ID != first.ID || !again.AcceptedAt.Equal(first.AcceptedAt) {
		t.Errorf("accepting again changed the record: %+v, was %+v", again, first)
	}
	var rows int
	var ip, agent, emailHash string
	must(t, "read record", f.pool.QueryRow(ctx,
		`SELECT count(*) OVER (), ip, user_agent, email_hash FROM legal_acceptances WHERE actor_id = $1`, f.user.ID).Scan(&rows, &ip, &agent, &emailHash))
	if rows != 1 || ip != "203.0.113.7" || agent != "First/1.0" || emailHash != testrepos.Hasher().Email("user@example.com") {
		t.Errorf("got %d rows, %s, %s, %s", rows, ip, agent, emailHash)
	}

}

func TestAcceptancesAreListedRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.publish(t, models.LegalMajor, "one")
	f.accept(t, ctx, f.user, "1.0")
	f.accept(t, ctx, f.user, "1.0")

	// An unknown client is stored as unknown.
	other := f.human(t, "other@example.com", &f.project.ID)
	f.accept(t, ctx, other, "1.0")
	var unknown bool
	must(t, "read record", f.pool.QueryRow(ctx, `SELECT ip IS NULL AND user_agent IS NULL FROM legal_acceptances WHERE actor_id = $1`, other.ID).Scan(&unknown))
	if !unknown {
		t.Error("an unknown IP and user agent must be null")
	}

	list, err := f.ops.ListProjectLegalAcceptances(as(ctx, f.owner), f.project.ID, models.LegalTerms)
	if err != nil || len(list) != 2 || list[0].ActorID != other.ID || list[1].ActorEmail == nil || *list[1].ActorEmail != "user@example.com" {
		t.Errorf("the project's list: %+v, %v", list, err)
	}
	_, err = f.ops.ListProjectLegalAcceptances(as(ctx, f.user), f.project.ID, models.LegalTerms)
	if err == nil {
		t.Error("a plain user can't list acceptances")
	}

	var entries int
	must(t, "count", f.pool.QueryRow(ctx,
		`SELECT count(*) FROM audit_log WHERE action = 'legal_document.accepted' AND project_id = $1 AND actor_id IN ($2, $3)`,
		f.project.ID, f.user.ID, other.ID).Scan(&entries))
	if entries != 2 {
		t.Errorf("want one audit entry per recorded acceptance, got %d", entries)
	}
}

// The record keeps the IP the project's server named with its API key, but not
// one named with another project's.
func TestAcceptanceKeepsTheIPItsProjectNamedRealDB(t *testing.T) {
	f := newFixture(t)
	f.publish(t, models.LegalMajor, "one")
	for name, tc := range map[string]struct{ key, want string }{
		"own":     {f.project.ID.String(), "198.51.100.4"},
		"another": {uuid.New().String(), "192.0.2.50"},
	} {
		user := f.human(t, name+"@example.com", &f.project.ID)
		f.accept(t, httpserver.WithClient(t.Context(), httpserver.Client{Peer: "192.0.2.50", Project: tc.key, IP: "198.51.100.4"}), user, "1.0")
		var ip string
		must(t, "read the record", f.pool.QueryRow(t.Context(), `SELECT ip FROM legal_acceptances WHERE actor_id = $1`, user.ID).Scan(&ip))
		if ip != tc.want {
			t.Errorf("%s project's key: IP = %q, want %q", name, ip, tc.want)
		}
	}
}

func TestAcceptancesAreAppendOnlyRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.publish(t, models.LegalMajor, "one")
	f.accept(t, clientinfo.With(ctx, clientinfo.Info{IP: new("203.0.113.7"), UserAgent: new("A")}), f.user, "1.0")

	refuse := func(sql string) {
		t.Helper()
		_, err := f.pool.Exec(ctx, sql)
		if err == nil {
			t.Errorf("this must be refused: %s", sql)
		}
	}
	for _, sql := range []string{
		`UPDATE legal_acceptances SET accepted_at = NOW() - INTERVAL '1 day'`,
		`UPDATE legal_acceptances SET content_hash = 'x'`,
		`UPDATE legal_acceptances SET source = 'sign_up'`,
		`UPDATE legal_acceptances SET email_hash = 'x'`,
		`UPDATE legal_acceptances SET language = 'en'`,
		`UPDATE legal_acceptances SET actor_id = uuidv7()`,
		`UPDATE legal_acceptances SET ip = NULL`,
		`UPDATE legal_acceptances SET user_agent = 'B'`,
		`DELETE FROM legal_acceptances`,
	} {
		refuse(sql)
	}
	_, err := f.pool.Exec(ctx, `DELETE FROM actors WHERE id = $1`, f.user.ID)
	must(t, "delete the account", err)
	refuse(`UPDATE legal_acceptances SET account_deleted_at = NOW() - INTERVAL '20 years'`)
	refuse(`UPDATE legal_acceptances SET ip = '198.51.100.9'`)
}

// purge deactivates the account and runs the purge job past its grace window.
func (f *fixture) purge(t *testing.T, actor *models.Actor) {
	t.Helper()
	must(t, "deactivate", f.r.Actors.Deactivate(t.Context(), actor.ID))
	must(t, "pause projects", f.r.Projects.DeactivatePersonalByOwner(t.Context(), actor.ID))
	_, err := f.pool.Exec(t.Context(), `UPDATE actors SET deactivated_at = NOW() - INTERVAL '31 days' WHERE id = $1`, actor.ID)
	must(t, "backdate", err)
	worker := jobs.NewEraser(sqlc.New(f.pool), database.NewPGXTxRunner(f.pool), f.r.Audit(), testrepos.Hasher(), testrepos.NoQueue{})
	must(t, "purge", worker.PurgeAccounts(t.Context(), jobs.PurgeDeactivatedActorsArgs{}))
}

type record struct {
	DeletedAt *time.Time
	LastHash  *string
	IP        *string
	Agent     *string
}

func (f *fixture) record(t *testing.T, actorID uuid.UUID) *record {
	t.Helper()
	var r record
	err := f.pool.QueryRow(t.Context(), `SELECT account_deleted_at, last_email_hash, ip, user_agent FROM legal_acceptances WHERE actor_id = $1`, actorID).
		Scan(&r.DeletedAt, &r.LastHash, &r.IP, &r.Agent)
	if err != nil {
		return nil
	}
	return &r
}

func TestAcceptancesOutliveTheAccountRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := clientinfo.With(t.Context(), clientinfo.Info{IP: new("203.0.113.7"), UserAgent: new("Agent/1.0")})
	doc := f.publish(t, models.LegalMajor, "one")
	kept := f.human(t, "kept@example.com", &f.project.ID)
	f.accept(t, ctx, f.user, "1.0")
	f.accept(t, ctx, kept, "1.0")
	_, err := f.pool.Exec(ctx, `UPDATE actors SET email = 'renamed@example.com' WHERE id = $1`, f.user.ID)
	must(t, "change email", err)
	f.purge(t, f.user)

	hasher := testrepos.Hasher()
	got := f.record(t, f.user.ID)
	if got == nil || got.DeletedAt == nil || got.LastHash == nil || *got.LastHash != hasher.Email("renamed@example.com") || got.IP == nil {
		t.Fatalf("the record must outlive the account, with a hash of its last email: %+v", got)
	}
	list, err := f.ops.ListProjectLegalAcceptances(as(ctx, f.owner), f.project.ID, models.LegalTerms)
	must(t, "list", err)
	i := slices.IndexFunc(list, func(a models.LegalAcceptance) bool { return a.ActorID == f.user.ID })
	if i < 0 || list[i].ActorEmail != nil || list[i].Version.String() != "1.0" || list[i].ContentHash != doc.ContentHash {
		t.Errorf("the list keeps the deleted account's record, without its email: %+v", list)
	}

	// The owner goes, and their project with every user in it.
	f.purge(t, f.owner)
	got = f.record(t, kept.ID)
	if got == nil || got.DeletedAt == nil || got.LastHash == nil || *got.LastHash != hasher.Email("kept@example.com") {
		t.Fatalf("deleting a project must keep its users' records: %+v", got)
	}
	text, err := f.r.Legal.GetByID(ctx, doc.ID)
	if err != nil || text.Content != "one" {
		t.Errorf("the accepted text must outlive the project: %+v, %v", text, err)
	}
}

func TestAcceptanceRetentionRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := clientinfo.With(t.Context(), clientinfo.Info{IP: new("203.0.113.7"), UserAgent: new("Agent/1.0")})
	doc := f.publish(t, models.LegalMajor, "one")

	// Accounts deleted some time ago, and one that still exists however old
	// its acceptance is.
	seed := func(deletedAt *time.Time) uuid.UUID {
		id := uuid.New()
		_, err := f.pool.Exec(ctx, `INSERT INTO legal_acceptances (actor_id, document_id, content_hash, source, accepted_at, ip, user_agent, account_deleted_at)
			VALUES ($1, $2, 'h', 'sign_up', NOW() - INTERVAL '30 years', '203.0.113.7', 'A', $3)`, id, doc.ID, deletedAt)
		must(t, "seed", err)
		return id
	}
	now := time.Now()
	ago := func(years, days int) *time.Time { return new(now.AddDate(-years, 0, -days)) }
	existing := seed(nil)
	underFive := seed(ago(5, -2))
	overFive := seed(ago(5, 2))
	underTen := seed(ago(10, -2))
	overTen := seed(ago(10, 2))

	worker := jobs.NewCleanupLegalAcceptancesWorker(f.r.Legal)
	for range 2 { // running it again changes nothing
		must(t, "cleanup", worker.Work(ctx, jobs.CleanupLegalAcceptancesArgs{}))
	}
	for name, c := range map[string]struct {
		id             uuid.UUID
		exists, client bool
	}{
		"existing account": {existing, true, true},
		"under 5 years":    {underFive, true, true},
		"over 5 years":     {overFive, true, false},
		"under 10 years":   {underTen, true, false},
		"over 10 years":    {overTen, false, false},
	} {
		r := f.record(t, c.id)
		if (r != nil) != c.exists {
			t.Errorf("%s: kept = %v, want %v", name, r != nil, c.exists)
			continue
		}
		if r != nil && ((r.IP != nil) != c.client || (r.Agent != nil) != c.client) {
			t.Errorf("%s: has client = %v, want %v", name, r.IP != nil, c.client)
		}
	}
}

func platformDoc(t *testing.T, kind models.LegalDocumentKind, version, change string, draft bool, body string) legal_documents.PlatformDocument {
	t.Helper()
	flag := "false"
	if draft {
		flag = "true"
	}
	doc, err := legal_documents.ParsePlatformDocument(kind, []byte("---\nversion: \""+version+"\"\nchange: "+change+"\nsummary: Changed.\ndraft: "+flag+"\n---\n"+body))
	must(t, "parse", err)
	return *doc
}

func TestPlatformSyncRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	sync := func(version, change string, draft bool, body string) {
		t.Helper()
		must(t, "sync "+version, f.ops.SyncPlatformDocumentsWith(ctx, []legal_documents.PlatformDocument{platformDoc(t, models.LegalTerms, version, change, draft, body)}))
	}
	want := func(when, version, content string) *models.LegalDocument {
		t.Helper()
		doc, err := f.ops.GetPlatformLegalDocument(ctx, models.LegalTerms)
		must(t, when, err)
		if doc.Version.String() != version || doc.Content != content {
			t.Fatalf("%s: got %s %q, want %s %q", when, doc.Version, doc.Content, version, content)
		}
		return doc
	}

	// What ships today: both are drafts.
	must(t, "sync the embedded documents", f.ops.SyncPlatformDocuments(ctx))
	for _, kind := range models.UserLegalDocuments {
		_, err := f.ops.GetPlatformLegalDocument(ctx, kind)
		wantErr(t, "a draft "+string(kind), err, database.ErrNotFound)
	}
	if len(f.queue.jobs) != 0 {
		t.Fatalf("a boot with drafts queued %v", f.queue.jobs)
	}

	sync("1.0", "major", false, "one")
	v1 := want("first version", "1.0", "one")
	if days := time.Until(v1.EffectiveAt).Hours() / 24; days < 29.9 || days > 30.1 {
		t.Errorf("a platform major takes effect in 30 days, got %.1f", days)
	}
	sync("1.0", "major", false, "one")
	sync("2.0", "major", true, "two, in progress")
	sync("1.0", "major", false, "edited without a new version")
	want("same version again", "1.0", "one")
	sync("1.1", "revision", false, "one and a bit")
	want("a revision", "1.1", "one and a bit")
	sync("1.0", "major", false, "one")
	want("an older release booting", "1.1", "one and a bit")

	// 2.0 never shipped, so 2.1 is what introduces the major.
	sync("2.1", "revision", false, "two")
	v21 := want("a skipped major", "2.1", "two")
	if v21.Change != models.LegalMajor || time.Until(v21.EffectiveAt) < 29*24*time.Hour {
		t.Errorf("the first version of a major is what people accept: %+v", v21)
	}

	// The boot purges the edge cache for each version, and emails only about
	// a major after the first.
	purges := 0
	for _, job := range f.queue.jobs {
		purge, ok := job.(cachetags.PurgeArgs)
		if ok && slices.Equal(purge.Tags, []string{cachetags.LegalDocument(nil, models.LegalTerms)}) {
			purges++
		}
	}
	if purges != 3 || len(f.queue.jobs) != 4 {
		t.Errorf("want 3 purges and a notice, got %+v", f.queue.jobs)
	}
	if told := f.queue.take(); len(told) != 1 || told[0].DocumentID != v21.ID {
		t.Errorf("notices went out for %+v", told)
	}
	var bySystem int
	must(t, "count", f.pool.QueryRow(ctx,
		`SELECT count(*) FROM audit_log WHERE action = 'legal_document.published' AND actor_kind = 'system' AND important`).Scan(&bySystem))
	if bySystem != 3 {
		t.Errorf("want 3 audit entries by the system, got %d", bySystem)
	}
}

// A purge that can't be queued doesn't stop the boot.
func TestPlatformSyncWithoutAQueueRealDB(t *testing.T) {
	f := newFixture(t)
	f.queue.err = errors.New("queue down")
	must(t, "sync", f.ops.SyncPlatformDocumentsWith(t.Context(), []legal_documents.PlatformDocument{platformDoc(t, models.LegalTerms, "1.0", "major", false, "one")}))
	_, err := f.ops.GetPlatformLegalDocument(t.Context(), models.LegalTerms)
	must(t, "published", err)
}

func TestConcurrentBootSyncRealDB(t *testing.T) {
	f := newFixture(t)
	docs := []legal_documents.PlatformDocument{
		platformDoc(t, models.LegalTerms, "1.0", "major", false, "terms"),
		platformDoc(t, models.LegalPrivacyPolicy, "1.0", "major", false, "policy"),
	}
	const instances = 10
	var wg sync.WaitGroup
	failures := make(chan error, instances)
	start := make(chan struct{})
	for range instances {
		ops := f.newOps()
		wg.Go(func() {
			<-start
			err := ops.SyncPlatformDocumentsWith(t.Context(), docs)
			if err != nil {
				failures <- err
			}
		})
	}
	close(start)
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Errorf("a boot failed: %v", err)
	}
	var versions, entries int
	must(t, "count versions", f.pool.QueryRow(t.Context(), `SELECT count(*) FROM legal_documents`).Scan(&versions))
	must(t, "count entries", f.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE action = 'legal_document.published'`).Scan(&entries))
	if versions != 2 || entries != 2 {
		t.Errorf("want each document published once, got %d versions and %d entries", versions, entries)
	}
}

func (f *fixture) syncAgreement(t *testing.T, version, pt, en string) {
	t.Helper()
	doc := platformDoc(t, models.LegalProjectAgreement, version, "major", false, pt)
	if en != "" {
		doc.Translations = []models.LegalText{{Language: models.LegalEnglish, Summary: "In English.", Content: en}}
	}
	must(t, "sync", f.ops.SyncPlatformDocumentsWith(t.Context(), []legal_documents.PlatformDocument{doc}))
}

// TestLanguagesArePublishedTogetherRealDB — a version has all of its
// languages from the start, and none joins, changes or leaves later.
func TestLanguagesArePublishedTogetherRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.syncAgreement(t, "1.0", "um", "one")
	f.syncAgreement(t, "1.0", "um", "another")
	f.syncAgreement(t, "1.0", "um", "")

	doc, err := f.ops.GetPlatformLegalDocument(ctx, models.LegalProjectAgreement)
	must(t, "current", err)
	want := []models.LegalText{
		{Language: models.LegalPortuguese, Summary: "Changed.", Content: "um", ContentHash: doc.ContentHash},
		{Language: models.LegalEnglish, Summary: "In English.", Content: "one", ContentHash: doc.Languages[len(doc.Languages)-1].ContentHash},
	}
	if doc.Content != "um" || doc.Summary != "Changed." || !slices.Equal(doc.Languages, want) || want[0].ContentHash == want[1].ContentHash {
		t.Fatalf("got %+v", doc)
	}
	byVersion, err := f.ops.GetPlatformLegalDocumentVersion(ctx, models.LegalProjectAgreement, "1.0")
	if err != nil || !slices.Equal(byVersion.Languages, want) {
		t.Errorf("by version: %+v, %v", byVersion, err)
	}
	for _, sql := range []string{
		`UPDATE legal_document_translations SET content = 'x'`,
		`DELETE FROM legal_document_translations`,
		`INSERT INTO legal_document_translations (document_id, language, summary, content, content_hash) SELECT document_id, 'en', 's', 'c', 'h' FROM legal_document_translations`,
	} {
		_, err = f.pool.Exec(ctx, sql)
		if err == nil || !strings.Contains(err.Error(), "never changes") {
			t.Errorf("%s: got %v", sql, err)
		}
	}
}

// TestAcceptingInALanguageRealDB — whoever accepts is on record with the text
// they read, in the CSV and in their own export too.
func TestAcceptingInALanguageRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.syncAgreement(t, "1.0", "um", "one")
	doc, err := f.ops.GetPlatformLegalDocument(ctx, models.LegalProjectAgreement)
	must(t, "current", err)
	portuguese, english := doc.Languages[0].ContentHash, doc.Languages[1].ContentHash
	reader := f.human(t, "reader@example.com", nil)
	accept := func(what string, actor *models.Actor, language *models.LegalLanguage, want models.LegalLanguage, hash string) {
		t.Helper()
		got, err := f.ops.AcceptPlatformLegalDocument(as(ctx, actor), models.LegalProjectAgreement, "1.0", language)
		must(t, what, err)
		if got.Language != want || got.ContentHash != hash {
			t.Errorf("%s: %+v", what, got)
		}
	}
	_, err = f.ops.AcceptPlatformLegalDocument(as(ctx, reader), models.LegalProjectAgreement, "1.0", new(models.LegalLanguage("fr")))
	wantErr(t, "a language it doesn't have", err, errs.ErrLegalLanguageUnavailable)
	accept("read in English", reader, new(models.LegalEnglish), models.LegalEnglish, english)
	accept("the first record stands", reader, nil, models.LegalEnglish, english)
	accept("nothing said is Portuguese", f.owner, nil, models.LegalPortuguese, portuguese)

	boss := f.human(t, "boss@example.com", nil)
	f.exec(t, `INSERT INTO platform_roles (actor_id, role) VALUES ($1, 'super_admin')`, boss.ID)
	raw, err := f.ops.ExportPlatformLegalAcceptances(as(ctx, boss), models.LegalProjectAgreement)
	must(t, "export", err)
	if !strings.Contains(string(raw), "reader@example.com,project_agreement,1.0,en,"+english+",signed_in,") ||
		!strings.Contains(string(raw), "owner@example.com,project_agreement,1.0,pt,"+portuguese+",signed_in,") {
		t.Errorf("the CSV must say the language:\n%s", raw)
	}
	mine, err := f.r.Actors.ListExportLegalAcceptances(ctx, reader.ID)
	if err != nil || len(mine) != 1 || mine[0].Language != models.LegalEnglish || mine[0].ContentHash != english {
		t.Errorf("the data export must say the language: %+v, %v", mine, err)
	}

	// The next version may not have the language.
	f.syncAgreement(t, "2.0", "dois", "")
	_, err = f.ops.AcceptPlatformLegalDocument(as(ctx, reader), models.LegalProjectAgreement, "2.0", new(models.LegalEnglish))
	wantErr(t, "a language it no longer has", err, errs.ErrLegalLanguageUnavailable)
}

// A project's documents have the one text it wrote.
func TestProjectDocumentLanguageRealDB(t *testing.T) {
	f := newFixture(t)
	published := f.publish(t, models.LegalMajor, "one")
	read, err := f.ops.GetProjectLegalDocument(t.Context(), f.project.ID, models.LegalTerms)
	must(t, "read", err)
	for _, doc := range []*models.LegalDocument{published, read} {
		if len(doc.Languages) != 1 || doc.Languages[0].Language != models.LegalPortuguese || doc.Languages[0].Content != "one" {
			t.Errorf("got %+v", doc.Languages)
		}
	}
	_, err = f.ops.AcceptProjectLegalDocument(as(t.Context(), f.user), f.project.ID, models.LegalTerms, "1.0", new(models.LegalEnglish))
	wantErr(t, "a language it doesn't have", err, errs.ErrLegalLanguageUnavailable)
}
