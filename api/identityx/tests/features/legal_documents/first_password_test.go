package legal_documents_test

import (
	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/gen/openapi"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
)

// A social login has nothing to tick, so a new account accepts with its first
// password.

func (s *LegalRequired) TestAFirstPasswordTakesATickForEachDocument() {
	google := s.withGoogle()
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.GoogleLogin(shop)
	s.Seed.Terms(shop, "1.0")
	policy := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(0)}
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "privacy_policy", policy)
	s.NoProblem(problem)

	google.As("ana", "ana@example.com")
	tokens, problem := s.SignInWithGoogle(shop)
	s.NoProblem(problem)
	ana := client.New(s.As(tokens.AccessToken))
	export, problem := ana.GetMyDataExport()
	s.NoProblem(problem)
	s.Equal(len(export.LegalAcceptances), 0)

	body := models.SetPasswordInput{Password: identityxtest.Password}
	_, problem = ana.PostSetPassword(body)
	s.IsProblem(problem, &errs.LegalAcceptanceRequiredError{Documents: []string{"terms", "privacy_policy"}})

	// The refused one set nothing: this is still the first.
	body.Documents = []models.DocumentTick{
		{Document: models.LegalTerms, Version: "1.0", Accepted: true},
		{Document: models.LegalPrivacyPolicy, Version: "1.0", Accepted: true},
	}
	_, problem = ana.PostSetPassword(body)
	s.NoProblem(problem)

	for _, document := range []string{"terms", "privacy_policy"} {
		acceptances, problem := owner.ListProjectLegalAcceptances(shop.ID, document)
		s.NoProblem(problem)
		s.Equal(len(acceptances), 1)
		s.Equal(acceptances[0].Version.String(), "1.0")
		s.Equal(acceptances[0].Source, models.LegalAcceptedAtSetPassword)
	}
}

// Who signed up with an email that isn't theirs ticked for themselves, and not
// for its owner, who Google proves later. Both stay on record.
func (s *LegalRequired) TestTheEmailsOwnerAcceptsForThemselves() {
	google := s.withGoogle()
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.GoogleLogin(shop)
	s.Seed.Terms(shop, "1.0")
	ticks := []models.DocumentTick{{Document: models.LegalTerms, Version: "1.0", Accepted: true}}
	register := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password, Documents: ticks}
	problem := s.Nobody().PostRegister(register, openapi.PostRegisterParams{ProjectId: &shop.ID})
	s.NoProblem(problem)

	google.As("ana", "ana@example.com")
	tokens, problem := s.SignInWithGoogle(shop)
	s.NoProblem(problem)
	ana := client.New(s.As(tokens.AccessToken))

	body := models.SetPasswordInput{Password: identityxtest.Password}
	_, problem = ana.PostSetPassword(body)
	s.IsProblem(problem, &errs.LegalAcceptanceRequiredError{Documents: []string{"terms"}})
	body.Documents = ticks
	_, problem = ana.PostSetPassword(body)
	s.NoProblem(problem)

	acceptances, problem := owner.ListProjectLegalAcceptances(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(len(acceptances), 2)
	s.Equal(acceptances[0].Source, models.LegalAcceptedAtSetPassword)
	s.Equal(acceptances[1].Source, models.LegalAcceptedAtSignUp)
}

// Who doesn't want to accept can still take their data and leave.
func (s *LegalRequired) TestLeavingWithoutAccepting() {
	google := s.withGoogle()
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.GoogleLogin(shop)
	s.Seed.Terms(shop, "1.0")
	s.DB.TimePasses(s, 31*day)
	google.As("ana", "ana@example.com")
	tokens, problem := s.SignInWithGoogle(shop)
	s.NoProblem(problem)
	ana := client.New(s.As(tokens.AccessToken))

	export, problem := ana.GetMyDataExport()
	s.NoProblem(problem)
	s.Equal(export.Actor.Email, new("ana@example.com"))
	problem = ana.PostDeactivate(openapi.DeactivateAccountRequest{})
	s.NoProblem(problem)
}
