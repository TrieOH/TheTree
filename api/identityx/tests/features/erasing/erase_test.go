// Package erasing_test covers internal/jobs: what is deleted for good, 30 days
// after somebody deletes it.
package erasing_test

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/cachetags"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/api"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

type fixture struct {
	*api.API

	n int
}

// newFixture has nobody in it. Its tests write rows, because what counts is
// when something was deleted, and which rows name it.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{API: api.New(t)}
	f.Exec(`TRUNCATE actors, organizations, projects, audit_log CASCADE`)
	return f
}

// eraseDeleted and purgeAccounts are the jobs.
func (f *fixture) eraseDeleted(t *testing.T) { t.Helper(); f.RunJob(t, "erase_deleted") }

func (f *fixture) purgeAccounts(t *testing.T) { t.Helper(); f.RunJob(t, "purge_deactivated_actors") }

func (f *fixture) id(t *testing.T, sql string, args ...any) uuid.UUID {
	t.Helper()
	return f.Database.One[uuid.UUID](t, sql, args...)
}

func (f *fixture) human(t *testing.T, project *uuid.UUID) uuid.UUID {
	t.Helper()
	f.n++
	return f.id(t, `INSERT INTO actors (project_id, password_hash, email, type) VALUES ($1, 'h', $2, 'human') RETURNING id`,
		project, fmt.Sprintf("user%d@example.com", f.n))
}

func (f *fixture) project(t *testing.T, owner uuid.UUID, org *uuid.UUID) uuid.UUID {
	t.Helper()
	return f.id(t, `INSERT INTO projects (owner_id, organization_id, name, brand_slug) VALUES ($1, $2, 'Acme', 'acme') RETURNING id`, owner, org)
}

func (f *fixture) org(t *testing.T, owner uuid.UUID) uuid.UUID {
	t.Helper()
	return f.id(t, `INSERT INTO organizations (owner_id, name) VALUES ($1, 'Org') RETURNING id`, owner)
}

// ago sets a table's column to some time ago.
func (f *fixture) ago(t *testing.T, table, column string, id uuid.UUID, d time.Duration) {
	t.Helper()
	f.Exec(`UPDATE `+table+` SET `+column+` = $2 WHERE id = $1`, id, time.Now().Add(-d))
}

func (f *fixture) wantRows(t *testing.T, what, table string, id uuid.UUID, want int) {
	t.Helper()
	if n := f.Database.Count(t, ``+table+` WHERE id = $1`, id); n != want {
		t.Errorf("%s: %d rows in %s, want %d", what, n, table, want)
	}
}

const (
	oneDay    = 24 * time.Hour
	justUnder = 30*oneDay - time.Minute
)

// TestEraseBoundaries — only what was deleted 30 days ago or more goes.
func TestEraseBoundaries(t *testing.T) {
	f := newFixture(t)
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
	member := new(projects["active"].project)
	closedUser := f.human(t, member)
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

	f.eraseDeleted(t)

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
func (f *fixture) mentions(t *testing.T, ids ...uuid.UUID) map[string]int {
	t.Helper()
	columns := f.Database.All[string](t, `
		SELECT c.table_name || '.' || c.column_name
		FROM information_schema.columns c
		JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE t.table_schema = current_schema() AND t.table_type = 'BASE TABLE' AND c.data_type = 'uuid'`)
	out := map[string]int{}
	for _, column := range columns {
		table, name, _ := strings.Cut(column, ".")
		out[column] = f.Database.Count(t, ``+table+` WHERE `+name+` = ANY($1)`, ids)
	}
	return out
}

// fill puts a row about the project, its user and the organization in every
// table that can have one.
func (f *fixture) fill(t *testing.T, project, user, org, owner uuid.UUID) (terms uuid.UUID) {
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
		f.Exec(`WITH ids AS (SELECT $1::uuid, $2::uuid, $3::uuid, $4::uuid) `+sql, project, user, org, owner)
	}
	f.Exec(`INSERT INTO api_keys (subject_id, project_id, name, display_prefix, key_hash, created_by) VALUES ($1, $2, 'k', 'p', 'h', $3)`, service, project, owner)
	terms = f.id(t, `INSERT INTO legal_documents (kind, project_id, major, revision, change, summary, content, content_hash, effective_at)
		VALUES ('terms', $1, 1, 0, 'major', 's', 'c', 'h', NOW()) RETURNING id`, project)
	f.Exec(`INSERT INTO legal_acceptances (actor_id, document_id, content_hash, source, ip) VALUES ($1, $2, 'h', 'sign_up', '203.0.113.7')`, user, terms)
	f.Exec(`INSERT INTO legal_notices (document_id, purpose) VALUES ($1, 'reminder')`, terms)
	f.Exec(`INSERT INTO legal_notice_recipients (document_id, purpose, actor_id) VALUES ($1, 'reminder', $2)`, terms, user)
	return terms
}

// TestEraseLeavesNothingBehind looks for the erased ids in every uuid
// column there is, so a new table that names a project, an organization or a
// user has to decide what happens to it.
func TestEraseLeavesNothingBehind(t *testing.T) {
	f := newFixture(t)
	owner, bystander := f.human(t, nil), f.human(t, nil)
	org := f.org(t, owner)
	project := f.project(t, owner, &org)
	user := f.human(t, &project)
	terms := f.fill(t, project, user, org, owner)

	// Another project with the same kinds of rows loses none.
	other := new(f.project(t, bystander, nil))
	otherUser := f.human(t, other)
	f.Exec(`INSERT INTO notifications (actor_id, kind, reference_id) VALUES ($1, 'org_invitation', uuidv7())`, bystander)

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
	f.eraseDeleted(t)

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
		if n := f.Database.One[int](t, sql); n != want {
			t.Errorf("%s: %d, want %d", sql, n, want)
		}
	}
	f.wantRows(t, "another project's user", "actors", otherUser, 1)

	// The 10 years of the acceptance start now, with a trace of the email.
	if n := f.Database.Count(t, `legal_acceptances WHERE document_id = $1 AND actor_id = $2 AND ip IS NOT NULL
		AND account_deleted_at > NOW() - INTERVAL '1 minute' AND last_email_hash = $3`,
		terms, user, testsetup.Hasher.Email("user3@example.com")); n != 1 {
		t.Error("the acceptance wasn't closed as the account purge does it")
	}

	purges := 0
	for _, purge := range jobstest.Args[httpcache.PurgeMessage](t, f.Jobs.Take(), httpcache.PurgeKind) {
		if slices.Contains(purge.Tags, cachetags.Profiles(project)) {
			purges++
		}
	}
	if purges != 1 {
		t.Errorf("want one purge of the project's cached pages, got %d", purges)
	}

	// A second run finds nothing to do.
	entries := f.Database.Count(t, `audit_log`)
	f.eraseDeleted(t)
	if n := f.Database.Count(t, `audit_log`); n != entries {
		t.Errorf("the second run wrote %d entries", n-entries)
	}
}

// TestEraseAtOnce — both jobs run at the same minute, and a queue can
// deliver either twice.
func TestEraseAtOnce(t *testing.T) {
	f := newFixture(t)
	const owners, users = 2, 201 // more users in each project than a transaction deletes
	for range owners {
		owner := f.human(t, nil)
		deleted, paused := f.project(t, owner, nil), f.project(t, owner, nil)
		for _, project := range []uuid.UUID{deleted, paused} {
			f.Exec(`INSERT INTO actors (project_id, password_hash, email, type) SELECT $1, 'h', n || '@example.com', 'human' FROM generate_series(1, $2) n`, project, users)
		}
		f.ago(t, "projects", "deleted_at", deleted, 31*oneDay)
		f.ago(t, "projects", "deactivated_at", paused, 31*oneDay)
		f.ago(t, "actors", "deactivated_at", owner, 31*oneDay)
	}
	var wg sync.WaitGroup
	for range 4 {
		for _, job := range []string{"erase_deleted", "purge_deactivated_actors"} {
			wg.Go(func() {
				if got := f.Jobs.Run(t, job, nil); got != jobs.Done {
					t.Errorf("%s: %s", job, got)
				}
			})
		}
	}
	wg.Wait()
	// A run skips what another holds, so what is left goes in the next one.
	f.purgeAccounts(t)
	const gone = owners + 2*owners*users
	for sql, want := range map[string]int{
		`SELECT COUNT(*) FROM actors`:                                                   0,
		`SELECT COUNT(*) FROM projects`:                                                 0,
		`SELECT COUNT(*) FROM audit_log WHERE action = 'project.erased'`:                2 * owners,
		`SELECT COUNT(*) FROM audit_log WHERE action = 'project.deleted'`:               owners,
		`SELECT COUNT(*) FROM audit_log WHERE action = 'user.deleted'`:                  gone,
		`SELECT COUNT(DISTINCT target_id) FROM audit_log WHERE action = 'user.deleted'`: gone,
	} {
		if n := f.Database.One[int](t, sql); n != want {
			t.Errorf("%s: %d, want %d", sql, n, want)
		}
	}
}

// TestPurgeAccounts — an account takes its paused projects and their
// users with it, and nothing of anybody else's.
func TestPurgeAccounts(t *testing.T) {
	f := newFixture(t)
	leaving, almost, staying := f.human(t, nil), f.human(t, nil), f.human(t, nil)
	own, almostOwn, org := f.project(t, leaving, nil), f.project(t, almost, nil), new(f.org(t, staying))
	shared := f.project(t, staying, org)
	user, almostUser, sharedUser := f.human(t, &own), f.human(t, &almostOwn), f.human(t, &shared)
	terms := f.id(t, `INSERT INTO legal_documents (kind, project_id, major, revision, change, summary, content, content_hash, effective_at)
		VALUES ('terms', $1, 1, 0, 'major', 's', 'c', 'h', NOW()) RETURNING id`, own)
	f.Exec(`INSERT INTO legal_acceptances (actor_id, document_id, content_hash, source) VALUES ($1, $2, 'h', 'sign_up')`, user, terms)
	f.Exec(`INSERT INTO project_members (project_id, actor_id, role) VALUES ($1, $2, 'admin')`, shared, leaving)
	// They closed the account 30 days ago; the projects paused in the same
	// request.
	for account, d := range map[uuid.UUID]time.Duration{leaving: 30 * oneDay, almost: justUnder} {
		f.ago(t, "actors", "deactivated_at", account, d)
		f.Exec(`UPDATE projects SET deactivated_at = NOW() WHERE owner_id = $1`, account)
	}
	// Left behind by a purge from before the job took a project's users.
	lost := new(uuid.New())
	orphan := f.human(t, lost)

	f.purgeAccounts(t)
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
	if n := f.Database.Count(t, `legal_acceptances WHERE actor_id = $1 AND account_deleted_at IS NOT NULL AND last_email_hash IS NOT NULL`, user); n != 1 {
		t.Error("the project user's acceptance wasn't closed")
	}
}
