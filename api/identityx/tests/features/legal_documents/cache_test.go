package legal_documents_test

import "IdentityX/models"

func (s *LegalDocuments) TestPublishingPurgesTheCachedPage() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.Terms(shop, "1.0")
	anyone := s.Nobody()

	_, problem := anyone.GetProjectLegalDocument(shop.ID, "terms")
	s.NoProblem(problem)
	page := anyone.LastResponse()

	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "two", AffectedUsers: new(0)}
	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.IsPurgedBy(page, owner.LastResponse())
}
