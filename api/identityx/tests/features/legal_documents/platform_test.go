package legal_documents_test

import (
	"IdentityX/gen/client"
	"testing/fstest"
	"time"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

// The platform's documents are files of a release. Starting it publishes what is
// new in them, and the release in these tests already published 1.0 of each. The app answers nobody before somebody has an account.

// release has these terms, and nothing new of the other documents.
func release(terms string) fstest.MapFS {
	return fstest.MapFS{
		"documents/terms.md":             {Data: []byte(terms)},
		"documents/privacy_policy.md":    {Data: []byte(draft("9.0"))},
		"documents/project_agreement.md": {Data: []byte(draft("9.0"))},
	}
}

func draft(version string) string { return file(version, "major", "true", "in progress") }

func file(version, change, draft, text string) string {
	return "---\nversion: \"" + version + "\"\nchange: " + change + "\nsummary: Changed.\ndraft: " + draft + "\n---\n" + text
}

func (s *LegalDocuments) deploy(files fstest.MapFS) {
	s.Helper()
	cfg := s.Config()
	cfg.LegalDocuments = files
	s.DeployApp(s.App(cfg))
}

func (s *LegalDocuments) TestARelease() {
	s.Seed.Person("somebody")
	s.deploy(release(file("1.1", "revision", "false", "one and a bit")))
	terms, problem := s.Nobody().GetPlatformLegalDocument("terms")
	s.NoProblem(problem)
	s.Equal(terms.Version.String(), "1.1")
	s.Equal(terms.Content, "one and a bit")

	s.deploy(release(file("2.0", "major", "false", "two")))
	terms, problem = s.Nobody().GetPlatformLegalDocument("terms")
	s.NoProblem(problem)
	s.Equal(terms.Version.String(), "2.0")
	s.Equal(terms.EffectiveAt.Sub(terms.PublishedAt).Round(time.Hour), 30*day)
}

func (s *LegalDocuments) TestAReleaseWithNothingNew() {
	s.Seed.Person("somebody")
	s.deploy(release(file("2.0", "major", "false", "two")))
	published, problem := s.Nobody().GetPlatformLegalDocument("terms")
	s.NoProblem(problem)

	for _, terms := range []string{
		file("2.0", "major", "false", "two"),
		file("2.0", "major", "false", "edited without a new version"),
		file("1.0", "major", "false", "an older release"),
		draft("3.0"),
	} {
		s.deploy(release(terms))
		current, problem := s.Nobody().GetPlatformLegalDocument("terms")
		s.NoProblem(problem)
		s.Equal(current, published)
	}
}

// 2.0 never went out, so 2.1 is what people accept.
func (s *LegalDocuments) TestAReleaseThatSkipsAMajor() {
	s.Seed.Person("somebody")
	s.deploy(release(file("2.1", "revision", "false", "two and a bit")))

	terms, problem := s.Nobody().GetPlatformLegalDocument("terms")
	s.NoProblem(problem)
	s.Equal(terms.Version.String(), "2.1")
	s.Equal(terms.Change, models.LegalMajor)
	s.Equal(terms.EffectiveAt.Sub(terms.PublishedAt).Round(time.Hour), 30*day)
}

// Nobody asked for it, so the edge hears of it from a job.
func (s *LegalDocuments) TestAReleasePurgesTheCachedPage() {
	admin := s.Seed.SuperAdmin("admin")
	s.Jobs.Take()
	s.deploy(release(file("1.1", "revision", "false", "one and a bit")))

	purges := jobstest.Args[httpcache.PurgeMessage](s, s.Jobs.Take(), httpcache.PurgeKind)
	s.Equal(len(purges), 1)
	s.Equal(purges[0].Tags, []string{cachetags.PlatformLegalDocument(models.LegalTerms)})

	terms, problem := s.Nobody().GetPlatformLegalDocument("terms")
	s.NoProblem(problem)
	log, problem := admin.ListPlatformAuditLog(client.ListPlatformAuditLogParams{TargetID: &terms.ID})
	s.NoProblem(problem)
	s.Equal(len(log.Items), 1)
	s.Equal(log.Items[0].Action, models.AuditLegalDocumentPublished)
	s.Equal(log.Items[0].ActorKind, models.AuditActorSystem)
	s.Equal(log.Items[0].Important, true)
}

// A version has all of its languages from the start, and none joins, changes or
// leaves later.
func (s *LegalDocuments) TestAReleaseInTwoLanguages() {
	s.Seed.Person("somebody")
	files := release(file("2.0", "major", "false", "dois"))
	files["documents/terms.en.md"] = &fstest.MapFile{Data: []byte(file("2.0", "major", "false", "two"))}
	s.deploy(files)
	terms, problem := s.Nobody().GetPlatformLegalDocument("terms")
	s.NoProblem(problem)
	s.Equal(len(terms.Languages), 2)
	s.Equal(terms.Languages[0].Language, models.LegalPortuguese)
	s.Equal(terms.Languages[0].Content, "dois")
	s.Equal(terms.Languages[1].Language, models.LegalEnglish)
	s.Equal(terms.Languages[1].Content, "two")

	files["documents/terms.en.md"] = &fstest.MapFile{Data: []byte(file("2.0", "major", "false", "another"))}
	s.deploy(files)
	delete(files, "documents/terms.en.md")
	s.deploy(files)
	after, problem := s.Nobody().GetPlatformLegalDocumentVersion("terms", "2.0")
	s.NoProblem(problem)
	s.Equal(after, terms)

	s.DB.Refuses(
		s,
		`UPDATE legal_document_translations SET content = 'x'`,
		`DELETE FROM legal_document_translations`,
		`INSERT INTO legal_document_translations (document_id, language, summary, content, content_hash) SELECT id, 'es', 's', 'c', 'h' FROM legal_documents`,
	)
}

func (s *LegalDocuments) TestAReleaseWithAMajorIsAnnounced() {
	ana := s.Seed.Person("ana")
	admin := s.Seed.SuperAdmin("admin")
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	user := s.Seed.User("user", shop)

	s.deploy(release(file("2.0", "major", "false", "two")))
	s.Jobs.Work(s)

	for _, who := range []*identityxtest.Person{ana, admin} {
		s.Equal(len(s.told(who, models.NotificationLegalPublished)), 1)
		s.Equal(len(s.Mail.To(s, who.Name+"@example.com")), 1)
	}

	// A project's user isn't the platform's.
	s.Equal(len(s.told(user, models.NotificationLegalPublished)), 0)
	s.Equal(len(s.Mail.To(s, "user@example.com")), 0)
}

// A withdrawn major stays gone, whatever the next release carries.
func (s *LegalDocuments) TestAReleaseAfterAWithdrawal() {
	ana := s.Seed.Person("ana")
	admin := s.Seed.SuperAdmin("admin")
	s.deploy(release(file("2.0", "major", "false", "two")))
	_, problem := ana.WithdrawPlatformLegalDocument("terms", "2.0")
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = admin.WithdrawPlatformLegalDocument("terms", "2.0")
	s.NoProblem(problem)

	for _, next := range []struct{ version, change, current string }{
		{version: "2.0", change: "major", current: "1.0"},
		{version: "2.1", change: "revision", current: "1.0"},
		{version: "3.0", change: "major", current: "3.0"},
	} {
		s.deploy(release(file(next.version, next.change, "false", next.version)))
		terms, problem := s.Nobody().GetPlatformLegalDocument("terms")
		s.NoProblem(problem)
		s.Equal(terms.Version.String(), next.current)
	}
}

// The first documents of all.

// Nobody is asked for a draft, even with the switch on.
func (s *NothingPublished) TestSigningUp() {
	s.Seed.Person("somebody")
	_, problem := s.Nobody().GetPlatformLegalDocument("terms")
	s.IsProblem(problem, errs.ErrLegalDocumentNotFound)

	body := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem = s.Nobody().PostRegister(body)
	s.NoProblem(problem)
}

// Everybody has an account already, so the first ones are only told in the app.
func (s *NothingPublished) TestTheFirstDocumentsSendNoEmail() {
	ana := s.Seed.Person("ana")
	s.DeployApp(s.App(s.Config()))
	s.Jobs.Work(s)

	told, problem := ana.ListMyNotifications(client.ListMyNotificationsParams{Kind: new(models.NotificationLegalPublished)})
	s.NoProblem(problem)
	s.Equal(len(told.Items), 2) // the terms and the privacy policy: she has no project
	s.Mail.Empty(s)
}
