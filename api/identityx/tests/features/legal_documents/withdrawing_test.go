package legal_documents_test

import (
	"strings"

	"IdentityX/gen/errs"
	"IdentityX/gen/openapi"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
)

// A major goes with its revisions, and the one before it is current again.
func (s *LegalDocuments) TestWithdrawingAMajor() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	first := s.Seed.Terms(shop, "1.0")
	s.Seed.Terms(shop, "2.0")
	s.Seed.Terms(shop, "2.1")

	_, problem := ana.WithdrawProjectLegalDocument(shop.ID, "terms", "2.0")
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = owner.WithdrawProjectLegalDocument(shop.ID, "terms", "2.0")
	s.NoProblem(problem)
	_, problem = owner.WithdrawProjectLegalDocument(shop.ID, "terms", "2.0")
	s.IsProblem(problem, errs.ErrLegalDocumentWithdrawn)
	_, problem = owner.WithdrawProjectLegalDocument(shop.ID, "terms", "2.1")
	s.IsProblem(problem, errs.ErrLegalDocumentWithdrawn)

	current, problem := ana.GetProjectLegalDocument(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(current.ID, first.ID)

	// Its text stays public, and it stays withdrawn.
	withdrawn, problem := ana.GetProjectLegalDocumentVersion(shop.ID, "terms", "2.0")
	s.NoProblem(problem)
	s.Equal(withdrawn.Content, "2.0")
	s.Equal(withdrawn.WithdrawnAt == nil, false)
	s.DB.Refuses(s, `UPDATE legal_documents SET withdrawn_at = NULL WHERE withdrawn_at IS NOT NULL`)
}

func (s *LegalDocuments) TestAMajorInEffectIsntWithdrawn() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.Terms(shop, "1.0")
	s.DB.TimePasses(s, 31*day)

	_, problem := owner.WithdrawProjectLegalDocument(shop.ID, "terms", "1.0")
	s.IsProblem(problem, errs.ErrLegalDocumentInEffect)
	s.DB.Refuses(s, `UPDATE legal_documents SET withdrawn_at = NOW()`)
}

// Nobody gets its number again, and a revision continues what is current.
func (s *LegalDocuments) TestPublishingAfterAWithdrawal() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.Terms(shop, "1.0")
	s.Seed.Terms(shop, "2.0")
	_, problem := owner.WithdrawProjectLegalDocument(shop.ID, "terms", "2.0")
	s.NoProblem(problem)

	body := models.PublishLegalDocumentInput{Change: models.LegalRevision, Summary: "Changed.", Content: "one and a bit"}
	revision, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Equal(revision.Version.String(), "1.1")

	body = models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "three", AffectedUsers: new(0)}
	major, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Equal(major.Version.String(), "3.0")
}

// Who accepted the withdrawn one needn't go back to the one before.
func (s *LegalDocuments) TestNobodyAcceptsAgainAfterAWithdrawal() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	early := s.Seed.User("early", shop)
	s.Seed.Terms(shop, "1.0")
	s.Seed.Terms(shop, "2.0")
	_, problem := early.AcceptProjectLegalDocument(shop.ID, "terms", openapi.AcceptLegalDocumentRequest{Version: "2.0"})
	s.NoProblem(problem)

	_, problem = owner.WithdrawProjectLegalDocument(shop.ID, "terms", "2.0")
	s.NoProblem(problem)
	_, problem = ana.AcceptProjectLegalDocument(shop.ID, "terms", openapi.AcceptLegalDocumentRequest{Version: "1.0"})
	s.NoProblem(problem)

	for _, who := range []*identityxtest.Person{ana, early} {
		mine, problem := who.GetMyLegalDocuments()
		s.NoProblem(problem)
		for _, document := range mine.Items {
			s.Equal(document.NeedsAcceptance, false)
		}
	}
}

func (s *LegalDocuments) TestEverybodyHearsOfAWithdrawal() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(1)}
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	_, problem = owner.WithdrawProjectLegalDocument(shop.ID, "terms", "1.0")
	s.NoProblem(problem)
	s.Equal(len(s.told(ana, models.NotificationLegalWithdrawn)), 1)
	published := s.told(ana, models.NotificationLegalPublished)
	s.Equal(len(published), 1)
	s.Equal(strings.Contains(string(published[0].Payload), `"withdrawn"`), true)

	// The emails that didn't go out yet never do.
	s.Jobs.Work(s)
	s.Mail.Empty(s)
}
