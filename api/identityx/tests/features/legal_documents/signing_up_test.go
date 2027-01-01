package legal_documents_test

import (
	"IdentityX/gen/errs"
	"IdentityX/gen/openapi"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
)

// What a sign-up ticks. With the switch off it can leave a document out, but
// what it sends is checked.

func (s *LegalDocuments) TestSigningUpWithoutATick() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.Terms(shop, "1.0")

	body := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem := s.Nobody().PostRegister(body, openapi.PostRegisterParams{ProjectId: &shop.ID})
	s.NoProblem(problem)
}

func (s *LegalDocuments) TestATickIsRecorded() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.Terms(shop, "1.0")
	s.Seed.Terms(shop, "2.0")
	s.Seed.Terms(shop, "2.1")
	in := openapi.PostRegisterParams{ProjectId: &shop.ID}

	outdated := []models.DocumentTick{{Document: models.LegalTerms, Version: "1.0", Accepted: true}}
	body := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password, Documents: outdated}
	problem := s.Nobody().PostRegister(body, in)
	s.IsProblem(problem, &errs.LegalVersionOutdatedError{Document: "terms", CurrentVersion: "2.1"})
	s.JSONEqual(problem.Extensions["current_version"], `"2.1"`)

	// The page was open while 2.1 came out.
	body.Documents = []models.DocumentTick{{Document: models.LegalTerms, Version: "2.0", Accepted: true}}
	problem = s.Nobody().PostRegister(body, in)
	s.NoProblem(problem)

	acceptances, problem := owner.ListProjectLegalAcceptances(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(len(acceptances), 1)
	s.Equal(acceptances[0].Version.String(), "2.0")
	s.Equal(acceptances[0].Source, models.LegalAcceptedAtSignUp)
}

func (s *LegalRequired) TestSigningUpTakesATickForEachDocument() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.Terms(shop, "1.0")
	policy := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(0)}
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "privacy_policy", policy)
	s.NoProblem(problem)
	in := openapi.PostRegisterParams{ProjectId: &shop.ID}

	body := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem = s.Nobody().PostRegister(body, in)
	s.IsProblem(problem, &errs.LegalAcceptanceRequiredError{Documents: []string{"terms", "privacy_policy"}})
	s.JSONEqual(problem.Extensions["documents"], `["terms", "privacy_policy"]`)

	body.Documents = []models.DocumentTick{
		{Document: models.LegalTerms, Version: "1.0", Accepted: true},
		{Document: models.LegalPrivacyPolicy, Version: "1.0", Accepted: false},
	}
	problem = s.Nobody().PostRegister(body, in)
	s.IsProblem(problem, &errs.LegalAcceptanceRequiredError{Documents: []string{"privacy_policy"}})

	// A refused sign-up leaves no account: the same email signs up.
	body.Documents[1].Accepted = true
	problem = s.Nobody().PostRegister(body, in)
	s.NoProblem(problem)

	for _, document := range []string{"terms", "privacy_policy"} {
		acceptances, problem := owner.ListProjectLegalAcceptances(shop.ID, document)
		s.NoProblem(problem)
		s.Equal(len(acceptances), 1)
	}
}

// A project's documents are only for its users.
func (s *LegalRequired) TestSigningUpOnThePlatform() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.Terms(shop, "2.0")

	body := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password, Documents: []models.DocumentTick{
		{Document: models.LegalTerms, Version: "1.0", Accepted: true},
		{Document: models.LegalPrivacyPolicy, Version: "1.0", Accepted: true},
	}}
	problem := s.Nobody().PostRegister(body)
	s.NoProblem(problem)
}
