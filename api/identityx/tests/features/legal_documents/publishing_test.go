package legal_documents_test

import (
	"time"

	"IdentityX/gen/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

func (s *LegalDocuments) TestAMajorAndARevisionAreNumbered() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	major := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(0)}
	revision := models.PublishLegalDocumentInput{Change: models.LegalRevision, Summary: "Changed.", Content: "one and a bit"}

	first, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", major)
	s.NoProblem(problem)
	s.Equal(first.Version.String(), "1.0")

	revised, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", revision)
	s.NoProblem(problem)
	s.Equal(revised.Version.String(), "1.1")

	major.Content = "two"
	second, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", major)
	s.NoProblem(problem)
	s.Equal(second.Version.String(), "2.0")

	// Every version stays, with its text.
	versions, problem := s.Nobody().ListProjectLegalDocumentVersions(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(len(versions), 3)
	s.Equal(versions[0].ID, second.ID)
	s.Equal(versions[1].ID, revised.ID)
	s.Equal(versions[2].ID, first.ID)

	old, problem := s.Nobody().GetProjectLegalDocumentVersion(shop.ID, "terms", "1.0")
	s.NoProblem(problem)
	s.Equal(old.Content, "one")

	current, problem := s.Nobody().GetProjectLegalDocument(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(current.ID, second.ID)
}

// The platform's are in the binary, and published when it starts.
func (s *LegalDocuments) TestEachDocumentHasItsOwnVersions() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(0)}

	terms, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	_, problem = s.Nobody().GetProjectLegalDocument(shop.ID, "privacy_policy")
	s.IsProblem(problem, errs.ErrLegalDocumentNotFound)

	platforms, problem := s.Nobody().ListPlatformLegalDocumentVersions("terms")
	s.NoProblem(problem)
	s.Equal(len(platforms), 1)
	s.Equal(platforms[0].ID == terms.ID, false)
}

func (s *LegalDocuments) TestWhatCantBePublished() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)

	body := models.PublishLegalDocumentInput{Change: models.LegalRevision, Summary: "Changed.", Content: "one"}
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, errs.ErrFirstLegalVersionNotMajor)

	body.Change = "small"
	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, errs.ErrInvalidLegalChange)

	body.Change = models.LegalMajor
	body.AffectedUsers = new(0)
	body.Content = " \n"
	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, errs.ErrLegalDocumentEmpty)

	body.Content = "one"
	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, errs.ErrLegalDocumentUnchanged)
}

// When it takes effect.

func (s *LegalDocuments) TestAMajorTakesEffectIn30Days() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(0)}

	major, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	notice := major.EffectiveAt.Sub(major.PublishedAt)
	s.Equal(notice.Round(time.Hour), 30*day)

	// A revision of a major to come applies with it.
	body = models.PublishLegalDocumentInput{Change: models.LegalRevision, Summary: "Changed.", Content: "one and a bit"}
	revision, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Equal(revision.EffectiveAt, major.EffectiveAt)
}

func (s *LegalDocuments) TestChoosingWhenAMajorTakesEffect() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(0)}

	body.EffectiveAt = new(time.Now().Add(29 * day))
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, errs.ErrLegalNoticeTooShort)

	body.EffectiveAt = new(time.Now().Add(45 * day).Truncate(time.Second))
	major, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Equal(major.EffectiveAt.Unix(), body.EffectiveAt.Unix())

	body.Change = models.LegalRevision
	body.Content = "one and a bit"
	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, errs.ErrLegalRevisionEffectiveDate)
}

// Who publishes.

func (s *LegalDocuments) TestOnlyTheOwnerPublishesAMajor() {
	owner := s.Seed.Person("owner")
	admin := s.Seed.Person("admin")
	shop := s.Seed.Project("shop", owner)
	s.Seed.ProjectAdmin(shop, admin)
	ana := s.Seed.User("ana", shop)
	server := s.Seed.Server(shop, owner)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(1)}

	_, problem := ana.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, authz.ErrInsufficientRole)

	_, problem = admin.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, authz.ErrInsufficientRole)

	_, problem = server.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, authz.ErrInsufficientRole)

	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
}

func (s *LegalDocuments) TestAdminsPublishARevision() {
	owner := s.Seed.Person("owner")
	admin := s.Seed.Person("admin")
	shop := s.Seed.Project("shop", owner)
	s.Seed.ProjectAdmin(shop, admin)
	server := s.Seed.Server(shop, owner)

	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(0)}
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	body = models.PublishLegalDocumentInput{Change: models.LegalRevision, Summary: "Changed.", Content: "one and a bit"}
	_, problem = server.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, authz.ErrInsufficientRole)

	_, problem = admin.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
}

func (s *LegalDocuments) TestOrganizationsOwnerPublishesAMajor() {
	boss := s.Seed.Person("boss")
	admin := s.Seed.Person("admin")
	acme := s.Seed.Org("acme", boss)
	shop := s.Seed.OrgProject("shop", boss, acme)
	s.Seed.ProjectAdmin(shop, admin)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(0)}

	_, problem := admin.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, authz.ErrInsufficientRole)

	_, problem = boss.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
}

// The owner says how many people a major reaches, so a wrong number publishes
// nothing, and tells nobody.
func (s *LegalDocuments) TestOwnerConfirmsHowManyPeopleAMajorReaches() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one"}

	_, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, &errs.LegalAffectedUsersMismatchError{AffectedUsers: 1})

	body.AffectedUsers = new(7)
	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, &errs.LegalAffectedUsersMismatchError{AffectedUsers: 1})

	_, problem = s.Nobody().GetProjectLegalDocument(shop.ID, "terms")
	s.IsProblem(problem, errs.ErrLegalDocumentNotFound)
	told, problem := ana.ListMyNotifications()
	s.NoProblem(problem)
	s.Equal(len(told.Items), 0)

	body.AffectedUsers = new(1)
	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
}

func (s *LegalDocuments) TestOnlyAMajorIsAnnounced() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)

	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(0)}
	major, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	notices := jobstest.Args[models.LegalNoticeJob](s, s.Jobs.Take(), "legal_notice.send")
	s.Equal(len(notices), 1)
	s.Equal(notices[0].DocumentID, major.ID)

	body = models.PublishLegalDocumentInput{Change: models.LegalRevision, Summary: "Changed.", Content: "one and a bit"}
	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	notices = jobstest.Args[models.LegalNoticeJob](s, s.Jobs.Take(), "legal_notice.send")
	s.Equal(len(notices), 0)
}

// People accepted the text, so the database itself refuses to change it.
func (s *LegalDocuments) TestAPublishedVersionNeverChanges() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(0)}
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	for _, change := range []string{
		`UPDATE legal_documents SET content = 'rewritten'`,
		`UPDATE legal_documents SET effective_at = NOW()`,
		`DELETE FROM legal_documents`,
	} {
		_, err := s.DB.Pool.Exec(s.Context(), change)
		if err == nil {
			s.Errorf("the database allowed %s", change)
		}
	}
}
