package jobs

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/cachetags"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

// sink keeps what was queued.
type sink struct {
	mu   sync.Mutex
	jobs []libjobs.Job
}

func (s *sink) Enqueue(_ context.Context, job libjobs.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs = append(s.jobs, job)
	return nil
}

func (s *sink) kinds() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.jobs))
	for _, job := range s.jobs {
		out = append(out, job.Kind())
	}
	return out
}

type eraseFixture struct {
	pool   *pgxpool.Pool
	eraser *Eraser
	queue  *sink
	n      int
}

func newEraseFixture(t *testing.T) *eraseFixture {
	t.Helper()
	f := &eraseFixture{pool: testdb.Postgres(t, "../../db/migrations"), queue: &sink{}}
	q := sqlc.New(f.pool)
	f.eraser = NewEraser(q, database.NewPGXTxRunner(f.pool), testrepos.New(q).Audit(), testrepos.Hasher(), f.queue)
	return f
}

func (f *eraseFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	_, err := f.pool.Exec(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (f *eraseFixture) id(t *testing.T, sql string, args ...any) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := f.pool.QueryRow(t.Context(), sql, args...).Scan(&id)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return id
}

func (f *eraseFixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	err := f.pool.QueryRow(t.Context(), sql, args...).Scan(&n)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (f *eraseFixture) human(t *testing.T, project *uuid.UUID) uuid.UUID {
	t.Helper()
	f.n++
	return f.id(t, `INSERT INTO actors (project_id, password_hash, email, type) VALUES ($1, 'h', $2, 'human') RETURNING id`,
		project, fmt.Sprintf("user%d@example.com", f.n))
}

func (f *eraseFixture) project(t *testing.T, owner uuid.UUID, org *uuid.UUID) uuid.UUID {
	t.Helper()
	return f.id(t, `INSERT INTO projects (owner_id, organization_id, name, brand_slug) VALUES ($1, $2, 'Acme', 'acme') RETURNING id`, owner, org)
}

func (f *eraseFixture) org(t *testing.T, owner uuid.UUID) uuid.UUID {
	t.Helper()
	return f.id(t, `INSERT INTO organizations (owner_id, name) VALUES ($1, 'Org') RETURNING id`, owner)
}

// ago sets a table's column to some time ago.
func (f *eraseFixture) ago(t *testing.T, table, column string, id uuid.UUID, d time.Duration) {
	t.Helper()
	f.exec(t, `UPDATE `+table+` SET `+column+` = $2 WHERE id = $1`, id, time.Now().Add(-d))
}

func (f *eraseFixture) wantRows(t *testing.T, what, table string, id uuid.UUID, want int) {
	t.Helper()
	if n := f.count(t, `SELECT COUNT(*) FROM `+table+` WHERE id = $1`, id); n != want {
		t.Errorf("%s: %d rows in %s, want %d", what, n, table, want)
	}
}

func mustErase(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("erase: %v", err)
	}
}

const (
	oneDay    = 24 * time.Hour
	justUnder = 30*oneDay - time.Minute
)

// TestEraseBoundariesRealDB — only what was deleted 30 days ago or more goes.
func TestEraseBoundariesRealDB(t *testing.T) {
	f := newEraseFixture(t)
	owner := f.human(t, nil)

	type seeded struct {
		project, user uuid.UUID
		stays         bool
	}
	projects := map[string]seeded{}
	add := func(name string, stays bool, prepare func(id uuid.UUID)) {
		id := f.project(t, owner, nil)
		s := seeded{project: id, user: f.human(t, &id), stays: stays}
		prepare(id)
		projects[name] = s
	}
	add("active", true, func(uuid.UUID) {})
	add("deleted today", true, func(id uuid.UUID) { f.ago(t, "projects", "deleted_at", id, 0) })
	add("deleted 29 days ago", true, func(id uuid.UUID) { f.ago(t, "projects", "deleted_at", id, 29*oneDay) })
	add("deleted a minute short of 30 days ago", true, func(id uuid.UUID) { f.ago(t, "projects", "deleted_at", id, justUnder) })
	add("only paused, long ago", true, func(id uuid.UUID) { f.ago(t, "projects", "deactivated_at", id, 90*oneDay) })
	add("deleted 30 days ago", false, func(id uuid.UUID) { f.ago(t, "projects", "deleted_at", id, 30*oneDay) })
	add("deleted 90 days ago", false, func(id uuid.UUID) { f.ago(t, "projects", "deleted_at", id, 90*oneDay) })

	// Accounts have a job of their own.
	closed := f.human(t, nil)
	f.ago(t, "actors", "deactivated_at", closed, 90*oneDay)
	member := projects["active"].project
	closedUser := f.human(t, &member)
	f.ago(t, "actors", "deactivated_at", closedUser, 90*oneDay)

	recent, old, waiting, active := f.org(t, owner), f.org(t, owner), f.org(t, owner), f.org(t, owner)
	f.ago(t, "organizations", "deleted_at", recent, justUnder)
	f.ago(t, "organizations", "deleted_at", old, 30*oneDay)
	f.ago(t, "organizations", "deleted_at", waiting, 60*oneDay)
	gone := f.project(t, owner, &old)
	f.ago(t, "projects", "deleted_at", gone, 31*oneDay)
	inside := f.project(t, owner, &waiting) // still active, which no route allows
	kept := f.project(t, owner, &active)
	f.ago(t, "projects", "deleted_at", kept, 40*oneDay)

	mustErase(t, f.eraser.EraseDeleted(t.Context(), EraseDeletedArgs{}))

	for name, s := range projects {
		want := 0
		if s.stays {
			want = 1
		}
		f.wantRows(t, "project "+name, "projects", s.project, want)
		f.wantRows(t, "user of a project "+name, "actors", s.user, want)
	}
	f.wantRows(t, "the owner", "actors", owner, 1)
	f.wantRows(t, "a deactivated account", "actors", closed, 1)
	f.wantRows(t, "a project's deactivated account", "actors", closedUser, 1)
	f.wantRows(t, "organization deleted short of 30 days ago", "organizations", recent, 1)
	f.wantRows(t, "organization deleted 30 days ago", "organizations", old, 0)
	f.wantRows(t, "its deleted project", "projects", gone, 0)
	f.wantRows(t, "deleted organization with an active project", "organizations", waiting, 1)
	f.wantRows(t, "its active project", "projects", inside, 1)
	f.wantRows(t, "active organization", "organizations", active, 1)
	f.wantRows(t, "its deleted project", "projects", kept, 0)
}

// outlives has the columns that may still name something erased, because the
// row has a period of its own or belongs to somebody else.
var outlives = []string{
	"audit_log.actor_id", "audit_log.target_id", "audit_log.project_id", "audit_log.organization_id",
	"legal_acceptances.actor_id", "legal_documents.project_id", "project_reports.project_id",
}

// mentions counts the rows of each table.column that hold one of the ids.
func (f *eraseFixture) mentions(t *testing.T, ids ...uuid.UUID) map[string]int {
	t.Helper()
	rows, err := f.pool.Query(t.Context(), `
		SELECT c.table_name || '.' || c.column_name
		FROM information_schema.columns c
		JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE t.table_schema = current_schema() AND t.table_type = 'BASE TABLE' AND c.data_type = 'uuid'`)
	if err != nil {
		t.Fatal(err)
	}
	var columns []string
	for rows.Next() {
		var column string
		err = rows.Scan(&column)
		if err != nil {
			t.Fatal(err)
		}
		columns = append(columns, column)
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	out := map[string]int{}
	for _, column := range columns {
		table, name, _ := strings.Cut(column, ".")
		out[column] = f.count(t, `SELECT COUNT(*) FROM `+table+` WHERE `+name+` = ANY($1)`, ids)
	}
	return out
}

// fill puts a row about the project, its user and the organization in every
// table that can have one.
func (f *eraseFixture) fill(t *testing.T, project, user, org, owner uuid.UUID) (terms uuid.UUID) {
	t.Helper()
	service := f.id(t, `INSERT INTO actors (project_id, auth_method, type) VALUES ($1, 'api_key', 'service') RETURNING id`, project)
	for _, sql := range []string{
		`INSERT INTO profiles (actor_id, handle, visibility) VALUES ($2, 'gone-user', 'public')`,
		`INSERT INTO profiles (organization_id, visibility) VALUES ($3, 'public')`,
		`INSERT INTO actor_external_identities (actor_id, provider, subject, email) VALUES ($2, 'google', 's', 'linked@example.com')`,
		`INSERT INTO org_members (organization_id, actor_id, role) VALUES ($3, $4, 'owner'), ($3, $2, 'member')`,
		`INSERT INTO project_members (project_id, actor_id, role) VALUES ($1, $4, 'owner'), ($1, $2, 'member')`,
		`INSERT INTO platform_roles (actor_id, role) VALUES ($2, 'support')`,
		`INSERT INTO project_oauth_providers (project_id, provider, client_id, encrypted_client_secret, callback_url) VALUES ($1, 'google', 'c', 's', 'u')`,
		`INSERT INTO oauth_login_states (state, provider, project_id, expires_at, link_actor_id) VALUES ('s', 'google', $1, NOW(), $2)`,
		`INSERT INTO crypto_keys (project_id, type, public_key, encrypted_private_key, algorithm) VALUES ($1, 'signing', 'p', 'k', 'a')`,
		`INSERT INTO blacklist_entries (project_id, created_by_actor_id, type, target) VALUES ($1, $2, 'actor', 'x')`,
		`INSERT INTO project_profile_schemas (project_id, schema) VALUES ($1, '{}')`,
		`INSERT INTO profile_schema_versions (project_id, version, schema) VALUES ($1, 1, '{}')`,
		`INSERT INTO email_templates (project_id, kind, subject, body) VALUES ($1, 'verify', 's', 'b')`,
		`INSERT INTO action_tokens (jti, purpose, actor_id, expires_at) VALUES (uuidv7(), 'email_verify', $2, NOW())`,
		`INSERT INTO email_change_requests (actor_id, old_email, new_email, old_token_hash, new_token_hash, expires_at) VALUES ($2, 'a', 'b', 'a', 'b', NOW())`,
		`INSERT INTO terms_of_service (project_id, content) VALUES ($1, 'c')`,
		`INSERT INTO tos_acceptances (actor_id, project_id, tos_version, content_hash) VALUES ($2, $1, 1, 'h')`,
		`INSERT INTO notifications (actor_id, kind) VALUES ($2, 'welcome')`,
		`INSERT INTO invitations (target_kind, project_id, email, role, invited_by, token_hash, expires_at) VALUES ('project', $1, 'invited@example.com', 'admin', $4, 'tp', NOW())`,
		`INSERT INTO invitations (target_kind, organization_id, email, role, invited_by, token_hash, expires_at) VALUES ('organization', $3, 'invited@example.com', 'admin', $4, 'to', NOW())`,
		`INSERT INTO notifications (actor_id, kind, payload, reference_id) SELECT $4, 'invitation_accepted', '{"email":"invited@example.com"}', id FROM invitations`,
		`INSERT INTO project_legal_identities (project_id, legal_name, tax_id_type, encrypted_tax_id) VALUES ($1, 'n', 'cpf', 'e')`,
		`INSERT INTO ownership_transfers (project_id, from_owner_id, to_owner_id, expires_at) VALUES ($1, $4, $4, NOW())`,
		`INSERT INTO ownership_transfers (organization_id, from_owner_id, to_owner_id, expires_at) VALUES ($3, $4, $4, NOW())`,
		`INSERT INTO ownership_transfers (project_id, to_organization_id, status, from_owner_id, to_owner_id, expires_at) VALUES ($1, $3, 'declined', $4, $4, NOW())`,
		`INSERT INTO bans (kind, project_id, actor_id, reason, banned_by) VALUES ('user', $1, $2, 'r', $4)`,
		`INSERT INTO ban_identities (ban_id, hash) SELECT id, 'h' FROM bans`,
		`INSERT INTO project_warnings (project_id, reason, warned_by) VALUES ($1, 'r', $4)`,
		`INSERT INTO project_reports (project_id, reason) VALUES ($1, 'scam')`,
		`INSERT INTO project_verifications (project_id) VALUES ($1)`,
		`INSERT INTO legal_document_drafts (project_id, kind, change, summary, content) VALUES ($1, 'terms', 'major', 's', 'c')`,
		`INSERT INTO audit_log (id, occurred_at, action, important, outcome, actor_kind, actor_id, target_type, target_id, project_id, organization_id)
			VALUES (uuidv7(), NOW(), 'user.login', FALSE, 'success', 'human', $2, 'user', $2, $1, $3)`,
	} {
		// Every statement names all four, so that one argument list fits.
		f.exec(t, `WITH ids AS (SELECT $1::uuid, $2::uuid, $3::uuid, $4::uuid) `+sql, project, user, org, owner)
	}
	f.exec(t, `INSERT INTO api_keys (subject_id, project_id, name, display_prefix, key_hash, created_by) VALUES ($1, $2, 'k', 'p', 'h', $3)`, service, project, owner)
	terms = f.id(t, `INSERT INTO legal_documents (kind, project_id, major, revision, change, summary, content, content_hash, effective_at)
		VALUES ('terms', $1, 1, 0, 'major', 's', 'c', 'h', NOW()) RETURNING id`, project)
	f.exec(t, `INSERT INTO legal_acceptances (actor_id, document_id, content_hash, source, ip) VALUES ($1, $2, 'h', 'sign_up', '203.0.113.7')`, user, terms)
	f.exec(t, `INSERT INTO legal_notices (document_id, purpose) VALUES ($1, 'reminder')`, terms)
	f.exec(t, `INSERT INTO legal_notice_recipients (document_id, purpose, actor_id) VALUES ($1, 'reminder', $2)`, terms, user)
	return terms
}

// TestEraseLeavesNothingBehindRealDB looks for the erased ids in every uuid
// column there is, so a new table that names a project, an organization or a
// user has to decide what happens to it.
func TestEraseLeavesNothingBehindRealDB(t *testing.T) {
	f := newEraseFixture(t)
	owner, bystander := f.human(t, nil), f.human(t, nil)
	org := f.org(t, owner)
	project := f.project(t, owner, &org)
	user := f.human(t, &project)
	terms := f.fill(t, project, user, org, owner)

	// Another project with the same kinds of rows loses none.
	other := f.project(t, bystander, nil)
	otherUser := f.human(t, &other)
	f.exec(t, `INSERT INTO notifications (actor_id, kind, reference_id) VALUES ($1, 'org_invitation', uuidv7())`, bystander)

	seeded := f.mentions(t, project, user, org)
	for column, n := range seeded {
		_, name, _ := strings.Cut(column, ".")
		named := slices.Contains([]string{"project_id", "organization_id", "actor_id"}, name)
		if named && n == 0 {
			t.Errorf("%s names nothing that will be erased: seed it in fill", column)
		}
	}

	f.ago(t, "projects", "deleted_at", project, 31*oneDay)
	f.ago(t, "organizations", "deleted_at", org, 31*oneDay)
	mustErase(t, f.eraser.EraseDeleted(t.Context(), EraseDeletedArgs{}))

	for column, n := range f.mentions(t, project, user, org) {
		if slices.Contains(outlives, column) {
			if n == 0 {
				t.Errorf("%s has a period of its own and lost its rows", column)
			}
			continue
		}
		if n != 0 {
			t.Errorf("%s still names something erased, %d times", column, n)
		}
	}
	for sql, want := range map[string]int{
		`SELECT COUNT(*) FROM legal_documents`: 1,
		`SELECT COUNT(*) FROM legal_notices`:   0,
		`SELECT COUNT(*) FROM bans`:            0,
		`SELECT COUNT(*) FROM ban_identities`:  0,
		`SELECT COUNT(*) FROM api_keys`:        0,
		`SELECT COUNT(*) FROM invitations`:     0,
		`SELECT COUNT(*) FROM notifications`:   1,
		`SELECT COUNT(*) FROM organizations`:   0,
		`SELECT COUNT(*) FROM projects`:        1,
		`SELECT COUNT(*) FROM actors`:          3,
		`SELECT COUNT(*) FROM audit_log WHERE action = 'project.erased' AND actor_kind = 'system' AND important AND organization_id IS NOT NULL`: 1,
		`SELECT COUNT(*) FROM audit_log WHERE action = 'organization.erased' AND actor_kind = 'system' AND important`:                            1,
		`SELECT COUNT(*) FROM audit_log WHERE action = 'user.deleted' AND actor_kind = 'system' AND project_id IS NOT NULL`:                      2,
	} {
		if n := f.count(t, sql); n != want {
			t.Errorf("%s: %d, want %d", sql, n, want)
		}
	}
	f.wantRows(t, "another project's user", "actors", otherUser, 1)

	// The 10 years of the acceptance start now, with a trace of the email.
	if n := f.count(t, `SELECT COUNT(*) FROM legal_acceptances WHERE document_id = $1 AND actor_id = $2 AND ip IS NOT NULL
		AND account_deleted_at > NOW() - INTERVAL '1 minute' AND last_email_hash = $3`,
		terms, user, testrepos.Hasher().Email("user3@example.com")); n != 1 {
		t.Error("the acceptance wasn't closed as the account purge does it")
	}

	purges := 0
	for _, job := range f.queue.jobs {
		purge, ok := job.(cachetags.PurgeArgs)
		if ok && slices.Contains(purge.Tags, cachetags.Profiles(&project)) {
			purges++
		}
	}
	if purges != 1 {
		t.Errorf("want one purge of the project's cached pages, got %v", f.queue.kinds())
	}

	// A second run finds nothing to do.
	entries := f.count(t, `SELECT COUNT(*) FROM audit_log`)
	mustErase(t, f.eraser.EraseDeleted(t.Context(), EraseDeletedArgs{}))
	if n := f.count(t, `SELECT COUNT(*) FROM audit_log`); n != entries {
		t.Errorf("the second run wrote %d entries", n-entries)
	}
}

// TestEraseInBatchesRealDB — a run that is out of time stops between batches
// and queues the next.
func TestEraseInBatchesRealDB(t *testing.T) {
	f := newEraseFixture(t)
	owner := f.human(t, nil)
	project := f.project(t, owner, nil)
	for range 5 {
		f.human(t, &project)
	}
	f.ago(t, "projects", "deleted_at", project, 31*oneDay)
	users := func() int { return f.count(t, `SELECT COUNT(*) FROM actors WHERE project_id = $1`, project) }

	// The clock moves a second each time it's read.
	clock := time.Now()
	f.eraser.now = func() time.Time { clock = clock.Add(time.Second); return clock }
	f.eraser.batch, f.eraser.runTime = 2, 3500*time.Millisecond
	mustErase(t, f.eraser.EraseDeleted(t.Context(), EraseDeletedArgs{}))
	if n := users(); n != 1 {
		t.Fatalf("%d users left, want two batches of 2 gone", n)
	}
	f.wantRows(t, "a project with users left", "projects", project, 1)
	if got := f.queue.kinds(); !slices.Equal(got, []string{"erase_deleted"}) {
		t.Errorf("queued %v, want the next run", got)
	}

	f.eraser.runTime = time.Hour
	mustErase(t, f.eraser.EraseDeleted(t.Context(), EraseDeletedArgs{}))
	f.wantRows(t, "the project", "projects", project, 0)
	if n := users(); n != 0 {
		t.Errorf("%d users left", n)
	}

	// The purge of accounts goes on as itself.
	f.queue.jobs = nil
	account := f.human(t, nil)
	f.ago(t, "actors", "deactivated_at", account, 31*oneDay)
	f.eraser.runTime = 0
	mustErase(t, f.eraser.PurgeAccounts(t.Context(), PurgeDeactivatedActorsArgs{}))
	f.wantRows(t, "an account after a run without time", "actors", account, 1)
	if got := f.queue.kinds(); !slices.Equal(got, []string{"purge_deactivated_actors"}) {
		t.Errorf("queued %v, want the next run", got)
	}
}

// TestEraseAtOnceRealDB — both jobs run at the same minute, and a queue can
// deliver either twice.
func TestEraseAtOnceRealDB(t *testing.T) {
	f := newEraseFixture(t)
	f.eraser.batch = 3
	for range 4 {
		owner := f.human(t, nil)
		deleted, paused := f.project(t, owner, nil), f.project(t, owner, nil)
		for range 7 {
			f.human(t, &deleted)
			f.human(t, &paused)
		}
		f.ago(t, "projects", "deleted_at", deleted, 31*oneDay)
		f.ago(t, "projects", "deactivated_at", paused, 31*oneDay)
		f.ago(t, "actors", "deactivated_at", owner, 31*oneDay)
	}
	run := func() []error {
		var wg sync.WaitGroup
		failures := make([]error, 8)
		for i := range failures {
			wg.Go(func() {
				if i%2 == 0 {
					failures[i] = f.eraser.EraseDeleted(t.Context(), EraseDeletedArgs{})
				} else {
					failures[i] = f.eraser.PurgeAccounts(t.Context(), PurgeDeactivatedActorsArgs{})
				}
			})
		}
		wg.Wait()
		return failures
	}
	for _, err := range run() {
		if err != nil {
			t.Errorf("a run failed: %v", err)
		}
	}
	// A run skips what another holds, so what is left goes in the next one.
	mustErase(t, f.eraser.PurgeAccounts(t.Context(), PurgeDeactivatedActorsArgs{}))
	for sql, want := range map[string]int{
		`SELECT COUNT(*) FROM actors`:                                                   0,
		`SELECT COUNT(*) FROM projects`:                                                 0,
		`SELECT COUNT(*) FROM audit_log WHERE action = 'project.erased'`:                8,
		`SELECT COUNT(*) FROM audit_log WHERE action = 'project.deleted'`:               4,
		`SELECT COUNT(*) FROM audit_log WHERE action = 'user.deleted'`:                  4 + 4*14,
		`SELECT COUNT(DISTINCT target_id) FROM audit_log WHERE action = 'user.deleted'`: 4 + 4*14,
	} {
		if n := f.count(t, sql); n != want {
			t.Errorf("%s: %d, want %d", sql, n, want)
		}
	}
}

// TestPurgeAccountsRealDB — an account takes its paused projects and their
// users with it, and nothing of anybody else's.
func TestPurgeAccountsRealDB(t *testing.T) {
	f := newEraseFixture(t)
	leaving, almost, staying := f.human(t, nil), f.human(t, nil), f.human(t, nil)
	own, almostOwn, org := f.project(t, leaving, nil), f.project(t, almost, nil), f.org(t, staying)
	shared := f.project(t, staying, &org)
	user, almostUser, sharedUser := f.human(t, &own), f.human(t, &almostOwn), f.human(t, &shared)
	terms := f.id(t, `INSERT INTO legal_documents (kind, project_id, major, revision, change, summary, content, content_hash, effective_at)
		VALUES ('terms', $1, 1, 0, 'major', 's', 'c', 'h', NOW()) RETURNING id`, own)
	f.exec(t, `INSERT INTO legal_acceptances (actor_id, document_id, content_hash, source) VALUES ($1, $2, 'h', 'sign_up')`, user, terms)
	f.exec(t, `INSERT INTO project_members (project_id, actor_id, role) VALUES ($1, $2, 'admin')`, shared, leaving)
	// They closed the account 30 days ago; the projects paused in the same
	// request.
	for account, d := range map[uuid.UUID]time.Duration{leaving: 30 * oneDay, almost: justUnder} {
		f.ago(t, "actors", "deactivated_at", account, d)
		f.exec(t, `UPDATE projects SET deactivated_at = NOW() WHERE owner_id = $1`, account)
	}
	// Left behind by a purge from before the job took a project's users.
	lost := uuid.New()
	orphan := f.human(t, &lost)

	mustErase(t, f.eraser.PurgeAccounts(t.Context(), PurgeDeactivatedActorsArgs{}))
	for what, row := range map[string]struct {
		table string
		id    uuid.UUID
		want  int
	}{
		"the account":                        {"actors", leaving, 0},
		"its paused project":                 {"projects", own, 0},
		"that project's user":                {"actors", user, 0},
		"an account a minute short":          {"actors", almost, 1},
		"its paused project, a minute short": {"projects", almostOwn, 1},
		"that one's user":                    {"actors", almostUser, 1},
		"a project it was an admin of":       {"projects", shared, 1},
		"that project's user, too":           {"actors", sharedUser, 1},
		"a user whose project was erased":    {"actors", orphan, 0},
	} {
		f.wantRows(t, what, row.table, row.id, row.want)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM legal_acceptances WHERE actor_id = $1 AND account_deleted_at IS NOT NULL AND last_email_hash IS NOT NULL`, user); n != 1 {
		t.Error("the project user's acceptance wasn't closed")
	}
}

// TestEraseGoesOnAfterAFailureRealDB — one account that can't go doesn't hold
// the others back, and the job is tried again.
func TestEraseGoesOnAfterAFailureRealDB(t *testing.T) {
	f := newEraseFixture(t)
	stuck, fine := f.human(t, nil), f.human(t, nil)
	f.org(t, stuck) // an active organization must have an owner
	f.ago(t, "actors", "deactivated_at", stuck, 60*oneDay)
	f.ago(t, "actors", "deactivated_at", fine, 40*oneDay)
	project := f.project(t, fine, nil)
	f.ago(t, "projects", "deleted_at", project, 40*oneDay)

	err := f.eraser.PurgeAccounts(t.Context(), PurgeDeactivatedActorsArgs{})
	if err == nil {
		t.Error("the failure must reach the queue")
	}
	f.wantRows(t, "the account that can't go", "actors", stuck, 1)
	f.wantRows(t, "the next account", "actors", fine, 0)
	f.wantRows(t, "the deleted project", "projects", project, 0)
}

// TestDeleteEndedInvitationsRealDB — 30 days from when each one ended, with
// the notifications that repeat it.
func TestDeleteEndedInvitationsRealDB(t *testing.T) {
	f := newEraseFixture(t)
	owner := f.human(t, nil)
	org := f.org(t, owner)
	r := testrepos.New(sqlc.New(f.pool))
	type invitation struct {
		id    uuid.UUID
		stays bool
	}
	all := map[string]invitation{}
	add := func(name, status string, expired time.Duration, responded *time.Duration, stays bool) {
		var at *time.Time
		if responded != nil {
			at = new(time.Now().Add(-*responded))
		}
		id := f.id(t, `INSERT INTO invitations (target_kind, organization_id, email, role, invited_by, token_hash, status, expires_at, responded_at)
			VALUES ('organization', $1, $2, 'member', $3, $2, $4, $5, $6) RETURNING id`, org, name+"@example.com", owner, status, time.Now().Add(-expired), at)
		f.exec(t, `INSERT INTO notifications (actor_id, kind, reference_id) VALUES ($1, 'invitation_accepted', $2), ($1, 'org_invitation', $2)`, owner, id)
		all[name] = invitation{id, stays}
	}
	add("open", "pending", -oneDay, nil, true)
	for _, status := range []string{"accepted", "declined", "revoked"} {
		add(status+"-30", status, 23*oneDay, new(30*oneDay), false)
		add(status+"-29", status, 60*oneDay, new(justUnder), true)
	}
	add("expired-30", "expired", 30*oneDay, nil, false)
	add("expired-29", "expired", justUnder, nil, true)
	add("unnoticed", "pending", 31*oneDay, nil, false) // the same run expires it first
	add("just-expired", "pending", time.Minute, nil, true)
	f.exec(t, `INSERT INTO notifications (actor_id, kind, reference_id) SELECT $1, 'something_else', id FROM invitations`, owner)

	mustErase(t, NewCleanupInvitationsWorker(r.Invitations, r.Notifications, r.Transfers).Work(t.Context(), CleanupInvitationsArgs{}))
	for name, inv := range all {
		rows, notified := 0, 1
		if inv.stays {
			rows, notified = 1, 3
		}
		f.wantRows(t, name, "invitations", inv.id, rows)
		if n := f.count(t, `SELECT COUNT(*) FROM notifications WHERE reference_id = $1`, inv.id); n != notified {
			t.Errorf("%s: %d notifications, want %d", name, n, notified)
		}
	}
}
