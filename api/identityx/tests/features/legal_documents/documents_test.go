package legal_documents_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"IdentityX/gen/cachetags"
	"IdentityX/internal/features/legal_documents"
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

func (f *fixture) accept(who *apitest.Client, version string) {
	f.T.Helper()
	f.tryAccept(who, version).Is(http.StatusOK)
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
