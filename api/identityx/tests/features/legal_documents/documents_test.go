package legal_documents_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/cachetags"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

const day = 24 * time.Hour

// fixture is a project with a user. Its terms are what the tests are about.
type fixture struct {
	*api.API

	owner   *api.Person // of the project
	user    *api.Person // of the project's own
	project *models.Project
	terms   string // their path
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{API: api.New(t)}
	f.owner = f.Person("owner@example.com")
	f.project = f.Project(f.owner, nil, "acmelegal")
	f.terms = api.ProjectPath(f.project, "/legal-documents/terms")
	f.user = f.human("user@example.com")
	return f
}

// human is one of the project's users.
func (f *fixture) human(email string) *api.Person {
	f.T.Helper()
	return f.User(f.project.ID, email)
}

// major and revision are what publishing one sends. A major says how many people
// it reaches.
func (f *fixture) major(content string) api.Object {
	f.T.Helper()
	reached := f.Database.Count(f.T, `actors WHERE project_id = $1 AND type = 'human' AND deactivated_at IS NULL AND deleted_at IS NULL`, f.project.ID)
	return api.Object{"change": "major", "summary": "Changed.", "content": content, "affected_users": reached}
}

func revision(content string) api.Object {
	return api.Object{"change": "revision", "summary": "Changed.", "content": content}
}

func (f *fixture) tryPublish(who *apitest.Client, body api.Object) apitest.Answer {
	f.T.Helper()
	return who.Call(http.MethodPost, f.terms+"/versions", body)
}

func (f *fixture) publish(body api.Object) *models.LegalDocument {
	f.T.Helper()
	return new(f.tryPublish(f.owner.Client, body).Read[models.LegalDocument](http.StatusOK))
}

// version is a version of the terms, or the current one.
func (f *fixture) version(number string) apitest.Answer {
	f.T.Helper()
	if number == "" {
		return f.Call(http.MethodGet, f.terms, nil)
	}
	return f.Call(http.MethodGet, f.terms+"/versions/"+number, nil)
}

func (f *fixture) tryAccept(who *apitest.Client, version string) apitest.Answer {
	f.T.Helper()
	return who.Call(http.MethodPost, f.terms+"/acceptances", api.Object{"version": version})
}

func (f *fixture) accept(who *apitest.Client, version string) models.LegalAcceptance {
	f.T.Helper()
	return f.tryAccept(who, version).Read[models.LegalAcceptance](http.StatusOK)
}

func (f *fixture) accepted(who *api.Person) []models.LegalAcceptance {
	f.T.Helper()
	return who.Call(http.MethodGet, f.terms+"/acceptances", nil).Read[struct{ Items []models.LegalAcceptance }](http.StatusOK).Items
}

// refused checks that a request was, and what the answer says.
func (f *fixture) refused(answer apitest.Answer, status int, slug, saying string) {
	f.T.Helper()
	answer.Problem(status, slug)
	if !strings.Contains(string(answer.Body), saying) {
		f.T.Errorf("want the answer to say %q: %s", saying, answer.Body)
	}
}

// unchangeable checks that the database refuses each of these.
func (f *fixture) unchangeable(sqls ...string) {
	f.T.Helper()
	for _, sql := range sqls {
		_, err := f.Pool.Exec(f.T.Context(), sql)
		if err == nil {
			f.T.Errorf("this must be refused: %s", sql)
		}
	}
}

func TestPublishingRules(t *testing.T) {
	f := newFixture(t)
	owner := f.owner.Client
	f.refused(f.tryPublish(owner, revision("one")), http.StatusBadRequest, "validation", "first version of a document is a major")
	f.refused(f.tryPublish(owner, api.Object{"change": "small", "summary": "Changed.", "content": "one"}), http.StatusBadRequest, "validation", "major, revision")
	f.refused(f.tryPublish(owner, f.major(" \n")), http.StatusBadRequest, "validation", "needs a text")

	v10, v11 := f.publish(f.major("one")), f.publish(revision("one and a bit"))
	f.tryPublish(owner, f.major("one and a bit")).Problem(http.StatusConflict, "legal-document-unchanged")
	v20 := f.publish(f.major("two"))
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
	notices := f.notices()
	told := make([]uuid.UUID, 0, len(notices))
	for _, notice := range notices {
		told = append(told, notice.DocumentID)
	}
	if !slices.Equal(told, []uuid.UUID{v10.ID, v20.ID}) {
		t.Errorf("notices went out for %v", told)
	}

	// Every version stays, with its text.
	versions := f.Call(http.MethodGet, f.terms+"/versions", nil).Read[struct{ Items []models.LegalDocument }](http.StatusOK).Items
	if len(versions) != 3 || versions[0].ID != v20.ID || versions[2].ID != v10.ID || versions[2].Summary != "Changed." {
		t.Fatalf("got %+v", versions)
	}
	if old := f.version("1.0").Read[models.LegalDocument](http.StatusOK); old.Content != "one" {
		t.Errorf("the text of 1.0: %+v", old)
	}
	if current := f.version("").Read[models.LegalDocument](http.StatusOK); current.ID != v20.ID {
		t.Errorf("the current version: %+v", current)
	}
	// The other document and the platform's have versions of their own.
	f.Call(http.MethodGet, api.ProjectPath(f.project, "/legal-documents/privacy_policy"), nil).Problem(http.StatusNotFound, "not-found")
	f.Call(http.MethodGet, "/legal-documents/terms", nil).Problem(http.StatusNotFound, "not-found")

	f.unchangeable(`UPDATE legal_documents SET content = 'rewritten'`, `UPDATE legal_documents SET effective_at = NOW()`, `DELETE FROM legal_documents`)
}

func TestOnlyTheOwnerPublishesAMajor(t *testing.T) {
	f := newFixture(t)
	admin, server := f.Person("admin@example.com"), f.WithKey(f.APIKey(t, f.owner.Token, f.project.ID))
	f.Join(api.ProjectPath(f.project, ""), f.owner, admin, models.InvitationRoleAdmin)
	told := f.Database.Count(t, `notifications`)

	f.tryPublish(f.user.Client, f.major("one")).Problem(http.StatusForbidden, "insufficient-role")
	f.tryPublish(admin.Client, f.major("one")).Problem(http.StatusForbidden, "insufficient-role")
	f.tryPublish(server, f.major("one")).Problem(http.StatusForbidden, "insufficient-role")
	for _, reached := range []any{nil, 7} {
		body := f.major("one")
		body["affected_users"] = reached
		f.refused(f.tryPublish(f.owner.Client, body), http.StatusConflict, "legal-affected-users-mismatch", `"affected_users":1`)
	}
	if n := f.Database.Count(t, `legal_documents`) + f.Database.Count(t, `legal_notices`) + f.Database.Count(t, `notifications`); n != told {
		t.Fatalf("a refused major left %d rows", n-told)
	}
	f.publish(f.major("one"))
	f.tryPublish(admin.Client, revision("one and a bit")).Is(http.StatusOK)
	f.tryPublish(server, revision("one and a half")).Problem(http.StatusForbidden, "insufficient-role")

	// An organization's project is its owner's, whoever created it.
	boss := f.Person("boss@example.com")
	f.Exec(`UPDATE projects SET organization_id = $1, owner_id = $2 WHERE id = $3`, f.Org(boss, "legal-org").ID, boss.ID, f.project.ID)
	f.tryPublish(f.owner.Client, f.major("two")).Problem(http.StatusForbidden, "insufficient-role")
	f.tryPublish(boss.Client, f.major("two")).Is(http.StatusOK)
}

func TestEffectiveDate(t *testing.T) {
	f := newFixture(t)
	want := time.Now().Add(45 * day).Truncate(time.Second)
	at := func(body api.Object, at time.Time) api.Object {
		body["effective_at"] = at
		return body
	}
	f.refused(f.tryPublish(f.owner.Client, at(f.major("one"), time.Now().Add(29*day))), http.StatusBadRequest, "validation", "at least 30 days")
	if doc := f.publish(at(f.major("one"), want)); !doc.EffectiveAt.Equal(want) {
		t.Errorf("effective at %s, want %s", doc.EffectiveAt, want)
	}
	f.refused(f.tryPublish(f.owner.Client, at(revision("two"), want)), http.StatusBadRequest, "validation", "leave effective_at out")
}

func TestAcceptingIsRefused(t *testing.T) {
	f := newFixture(t)
	f.publish(f.major("one"))
	f.publish(f.major("two"))
	f.publish(revision("two and a bit"))
	f.refused(f.tryAccept(f.user.Client, "1.0"), http.StatusConflict, "legal-version-outdated", `"current_version":"2.1"`)
	f.tryAccept(f.owner.Client, "2.1").Problem(http.StatusForbidden, "actor-not-in-project")
	f.user.Call(http.MethodPost, "/legal-documents/terms/acceptances", api.Object{"version": "1.0"}).Problem(http.StatusForbidden, "actor-not-in-project")
	f.tryAccept(f.WithKey(f.APIKey(t, f.owner.Token, f.project.ID)), "2.1").Problem(http.StatusUnauthorized, "unauthenticated")
	if list := f.accepted(f.owner); len(list) != 0 {
		t.Errorf("a refused acceptance was recorded: %+v", list)
	}
}

// The first acceptance of a major stands: which version was shown, from where,
// and who it was.
func TestTheRecordOfAnAcceptance(t *testing.T) {
	f := newFixture(t)
	f.publish(f.major("one"))
	f.publish(f.major("two"))
	f.publish(revision("two and a bit"))
	own, others := f.APIKey(t, f.owner.Token, f.project.ID), f.APIKey(t, f.AppOwner().Token, f.App.ID)
	from := func(who *api.Person, agent, key string) *apitest.Client {
		return who.With("User-Agent", agent).With("X-Client-IP", "198.51.100.4").With("X-Client-IP-Key", key)
	}

	first := f.accept(from(f.user, "First/1.0", own), "2.0") // a stale revision of the current major
	if first.Version.String() != "2.0" || first.Source != models.LegalAcceptedSignedIn || len(first.ContentHash) != 64 {
		t.Errorf("got %+v", first)
	}
	again := f.accept(from(f.user, "Second/1.0", others), "2.0")
	if again.ID != first.ID || !again.AcceptedAt.Equal(first.AcceptedAt) {
		t.Errorf("accepting again changed the record: %+v, was %+v", again, first)
	}
	// Its project's server may name the IP. Another's may not.
	other := f.human("other@example.com")
	f.accept(from(other, "First/1.0", others), "2.1")
	for who, ip := range map[*api.Person]string{f.user: "198.51.100.4", other: "192.0.2.1"} {
		if n := f.Database.Count(t, `legal_acceptances WHERE actor_id = $1 AND ip = $2 AND user_agent = 'First/1.0' AND email_hash = $3`,
			who.ID, ip, testsetup.Hasher.Email(*who.Email)); n != 1 {
			t.Errorf("%s has %d records from %s, want 1", *who.Email, n, ip)
		}
	}

	f.unchangeable(
		`UPDATE legal_acceptances SET accepted_at = NOW() - INTERVAL '1 day'`,
		`UPDATE legal_acceptances SET content_hash = 'x'`,
		`UPDATE legal_acceptances SET source = 'sign_up'`,
		`UPDATE legal_acceptances SET email_hash = 'x'`,
		`UPDATE legal_acceptances SET language = 'en'`,
		`UPDATE legal_acceptances SET actor_id = uuidv7()`,
		`UPDATE legal_acceptances SET ip = NULL`,
		`UPDATE legal_acceptances SET user_agent = 'B'`,
		`DELETE FROM legal_acceptances`,
	)
	f.Exec(`DELETE FROM actors WHERE id = $1`, f.user.ID)
	f.unchangeable(`UPDATE legal_acceptances SET account_deleted_at = NOW() - INTERVAL '20 years'`, `UPDATE legal_acceptances SET ip = '198.51.100.9'`)
}

// purge deactivates an account, and deletes it 31 days later.
func (f *fixture) purge(who *api.Person, projects ...string) {
	f.T.Helper()
	who.Call(http.MethodPost, "/auth/deactivate", api.Object{"confirm_project_names": projects}).Is(http.StatusNoContent)
	f.Exec(`UPDATE actors SET deactivated_at = NOW() - INTERVAL '31 days' WHERE id = $1`, who.ID)
	f.RunJob(f.T, "purge_deactivated_actors")
}

func TestAcceptancesOutliveTheAccount(t *testing.T) {
	f := newFixture(t)
	doc := f.publish(f.major("one"))
	kept := f.human("kept@example.com")
	f.accept(f.user.Client, "1.0")
	f.accept(kept.Client, "1.0")
	closed := func(who *api.Person, email string) {
		t.Helper()
		if n := f.Database.Count(t, `legal_acceptances WHERE actor_id = $1 AND account_deleted_at IS NOT NULL AND ip IS NOT NULL AND last_email_hash = $2`,
			who.ID, testsetup.Hasher.Email(email)); n != 1 {
			t.Errorf("the record of %s must outlive the account, with a hash of its last email", email)
		}
	}
	f.Exec(`UPDATE actors SET email = 'renamed@example.com' WHERE id = $1`, f.user.ID)
	f.purge(f.user)
	closed(f.user, "renamed@example.com")
	list := f.accepted(f.owner)
	i := slices.IndexFunc(list, func(a models.LegalAcceptance) bool { return a.ActorID == f.user.ID })
	if i < 0 || list[i].ActorEmail != nil || list[i].Version.String() != "1.0" || list[i].ContentHash != doc.ContentHash {
		t.Errorf("the list keeps the deleted account's record, without its email: %+v", list)
	}

	// The owner goes, and their project with every user in it.
	f.purge(f.owner, "acmelegal")
	closed(kept, "kept@example.com")
	if n := f.Database.Count(t, `legal_documents WHERE id = $1 AND content = 'one'`, doc.ID); n != 1 {
		t.Error("the accepted text must outlive the project")
	}
}

// Who accepted from where is kept for 5 years after the account is gone, and
// that they did for 10.
func TestAcceptancesAreForgotten(t *testing.T) {
	f := newFixture(t)
	doc := f.publish(f.major("one"))
	now := time.Now()
	ago := func(years, days int) *time.Time { return new(now.AddDate(-years, 0, -days)) }
	type seeded struct {
		deletedAt      *time.Time
		exists, client bool
	}
	ids := map[uuid.UUID]seeded{}
	for _, s := range []seeded{
		{nil, true, true}, {ago(5, -2), true, true}, {ago(5, 2), true, false}, {ago(10, -2), true, false}, {ago(10, 2), false, false},
	} {
		id := uuid.New()
		ids[id] = s
		f.Exec(`INSERT INTO legal_acceptances (actor_id, document_id, content_hash, source, accepted_at, ip, user_agent, account_deleted_at)
			VALUES ($1, $2, 'h', 'sign_up', NOW() - INTERVAL '30 years', '203.0.113.7', 'A', $3)`, id, doc.ID, s.deletedAt)
	}
	for range 2 { // running it again changes nothing
		f.RunJob(t, "cleanup_legal_acceptances")
	}
	for id, s := range ids {
		exists := f.Database.Count(t, `legal_acceptances WHERE actor_id = $1`, id) == 1
		client := f.Database.Count(t, `legal_acceptances WHERE actor_id = $1 AND ip IS NOT NULL AND user_agent IS NOT NULL`, id) == 1
		if exists != s.exists || client != s.client {
			t.Errorf("deleted at %v: kept %v with its client %v, want %v and %v", s.deletedAt, exists, client, s.exists, s.client)
		}
	}
}

// ── the platform's, which are files in the binary ─────────────────────────

func platformDoc(t *testing.T, kind models.LegalDocumentKind, version, change string, draft bool, body string) legal_documents.PlatformDocument {
	t.Helper()
	flag := "false"
	if draft {
		flag = "true"
	}
	doc, err := legal_documents.ParsePlatformDocument(kind, []byte("---\nversion: \""+version+"\"\nchange: "+change+"\nsummary: Changed.\ndraft: "+flag+"\n---\n"+body))
	api.Must(t, "parse", err)
	return *doc
}

// start does what starting with these files does.
func (f *fixture) start(docs ...legal_documents.PlatformDocument) {
	f.T.Helper()
	api.Must(f.T, "start", f.LegalDocuments.SyncPlatformDocumentsWith(f.T.Context(), docs))
}

func (f *fixture) platform(kind models.LegalDocumentKind) *models.LegalDocument {
	f.T.Helper()
	return new(f.Call(http.MethodGet, "/legal-documents/"+string(kind), nil).Read[models.LegalDocument](http.StatusOK))
}

func TestStartingPublishesThePlatforms(t *testing.T) {
	f := newFixture(t)
	f.Jobs.Take()
	const published = `audit_log WHERE action = 'legal_document.published' AND actor_kind = 'system' AND important`
	before := f.Database.Count(t, published)
	start := func(version, change string, draft bool, body string) {
		t.Helper()
		f.start(platformDoc(t, models.LegalTerms, version, change, draft, body))
	}
	want := func(when, version, content string) *models.LegalDocument {
		t.Helper()
		doc := f.platform(models.LegalTerms)
		if doc.Version.String() != version || doc.Content != content {
			t.Fatalf("%s: got %s %q, want %s %q", when, doc.Version, doc.Content, version, content)
		}
		return doc
	}

	start("1.0", "major", true, "draft")
	f.Call(http.MethodGet, "/legal-documents/terms", nil).Problem(http.StatusNotFound, "not-found")
	if queued := f.Jobs.Take(); len(queued) != 0 {
		t.Fatalf("starting with a draft queued %v", queued)
	}

	start("1.0", "major", false, "one")
	v1 := want("first version", "1.0", "one")
	if days := time.Until(v1.EffectiveAt).Hours() / 24; days < 29.9 || days > 30.1 {
		t.Errorf("a platform major takes effect in 30 days, got %.1f", days)
	}
	start("1.0", "major", false, "one")
	start("2.0", "major", true, "two, in progress")
	start("1.0", "major", false, "edited without a new version")
	want("same version again", "1.0", "one")
	start("1.1", "revision", false, "one and a bit")
	want("a revision", "1.1", "one and a bit")
	start("1.0", "major", false, "one")
	want("an older release starting", "1.1", "one and a bit")

	// 2.0 never shipped, so 2.1 is what introduces the major.
	start("2.1", "revision", false, "two")
	v21 := want("a skipped major", "2.1", "two")
	if v21.Change != models.LegalMajor || time.Until(v21.EffectiveAt) < 29*day {
		t.Errorf("the first version of a major is what people accept: %+v", v21)
	}

	// Each version purges the shared cache, and only a major after the first
	// is emailed about.
	purges, queued := 0, f.Jobs.Take()
	for _, purge := range jobstest.Args[httpcache.PurgeMessage](t, queued, httpcache.PurgeKind) {
		if slices.Contains(purge.Tags, cachetags.PlatformLegalDocument(models.LegalTerms)) {
			purges++
		}
	}
	if purges != 3 || len(queued) != 4 {
		t.Errorf("want 3 purges and a notice, got %+v", queued)
	}
	if told := jobstest.Args[models.LegalNoticeJob](t, queued, "legal_notice.send"); len(told) != 1 || told[0].DocumentID != v21.ID {
		t.Errorf("notices went out for %+v", told)
	}
	if n := f.Database.Count(t, published) - before; n != 3 {
		t.Errorf("want 3 audit entries by the system, got %d", n)
	}
}

func (f *fixture) startWithAgreement(version, pt, en string) {
	f.T.Helper()
	doc := platformDoc(f.T, models.LegalProjectAgreement, version, "major", false, pt)
	if en != "" {
		doc.Translations = []models.LegalText{{Language: models.LegalEnglish, Summary: "In English.", Content: en}}
	}
	f.start(doc)
}

// A version has all of its languages from the start, and none joins, changes or
// leaves later.
func TestLanguagesArePublishedTogether(t *testing.T) {
	f := newFixture(t)
	f.startWithAgreement("1.0", "um", "one")
	f.startWithAgreement("1.0", "um", "another")
	f.startWithAgreement("1.0", "um", "")

	doc := f.platform(models.LegalProjectAgreement)
	want := []models.LegalText{
		{Language: models.LegalPortuguese, Summary: "Changed.", Content: "um", ContentHash: doc.ContentHash},
		{Language: models.LegalEnglish, Summary: "In English.", Content: "one", ContentHash: doc.Languages[len(doc.Languages)-1].ContentHash},
	}
	if doc.Content != "um" || doc.Summary != "Changed." || !slices.Equal(doc.Languages, want) || want[0].ContentHash == want[1].ContentHash {
		t.Fatalf("got %+v", doc)
	}
	byVersion := f.Call(http.MethodGet, "/legal-documents/project_agreement/versions/1.0", nil).Read[models.LegalDocument](http.StatusOK)
	if !slices.Equal(byVersion.Languages, want) {
		t.Errorf("by version: %+v", byVersion)
	}
	f.unchangeable(
		`UPDATE legal_document_translations SET content = 'x'`,
		`DELETE FROM legal_document_translations`,
		`INSERT INTO legal_document_translations (document_id, language, summary, content, content_hash) SELECT id, 'es', 's', 'c', 'h' FROM legal_documents`,
	)
}

// Whoever accepts is on record with the text they read, in the CSV and in their
// own export too.
func TestAcceptingInALanguage(t *testing.T) {
	f := newFixture(t)
	f.startWithAgreement("1.0", "um", "one")
	doc := f.platform(models.LegalProjectAgreement)
	portuguese, english := doc.Languages[0].ContentHash, doc.Languages[1].ContentHash
	reader, owner := f.Person("reader@example.com"), f.owner
	const path = "/legal-documents/project_agreement/acceptances"
	accept := func(who *api.Person, version string, language any) apitest.Answer {
		return who.Call(http.MethodPost, path, api.Object{"version": version, "language": language})
	}
	accepted := func(answer apitest.Answer, language models.LegalLanguage, hash string) {
		t.Helper()
		if got := answer.Read[models.LegalAcceptance](http.StatusOK); got.Language != language || got.ContentHash != hash {
			t.Errorf("got %+v, want it in %s", got, language)
		}
	}
	f.refused(accept(reader, "1.0", "fr"), http.StatusBadRequest, "validation", "no text in that language")
	accepted(accept(reader, "1.0", "en"), models.LegalEnglish, english)
	accepted(accept(reader, "1.0", nil), models.LegalEnglish, english) // the first record stands
	accepted(accept(owner, "1.0", nil), models.LegalPortuguese, portuguese)

	_, boss := f.PlatformAdmin(t, "boss@example.com", models.PlatformRoleSuperAdmin)
	csv := f.As(boss).Call(http.MethodGet, path+".csv", nil)
	csv.Is(http.StatusOK)
	if !strings.Contains(string(csv.Body), "reader@example.com,project_agreement,1.0,en,"+english+",signed_in,") ||
		!strings.Contains(string(csv.Body), "owner@example.com,project_agreement,1.0,pt,"+portuguese+",signed_in,") {
		t.Errorf("the CSV must say the language:\n%s", csv.Body)
	}
	mine := reader.Call(http.MethodGet, "/me/export", nil).Read[models.AccountDataExport](http.StatusOK).LegalAcceptances
	if len(mine) != 1 || mine[0].Language != models.LegalEnglish || mine[0].ContentHash != english {
		t.Errorf("the data export must say the language: %+v", mine)
	}

	f.startWithAgreement("2.0", "dois", "") // which may not have the language
	f.refused(accept(reader, "2.0", "en"), http.StatusBadRequest, "validation", "no text in that language")
}
