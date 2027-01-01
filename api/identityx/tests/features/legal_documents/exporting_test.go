package legal_documents_test

import (
	"strings"

	"IdentityX/gen/openapi"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
)

func (s *LegalDocuments) TestHowManyAccepted() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	s.Seed.User("leo", shop)
	s.Seed.Terms(shop, "1.0")
	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	stats, problem := owner.GetProjectLegalStats(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(stats.ActiveUsers, 2)
	s.Equal(len(stats.Versions), 1)
	s.Equal(stats.Versions[0].Accepted, 1)
	s.Equal(stats.Versions[0].Pending, 1)
}

func (s *LegalDocuments) TestExportingWhoAccepted() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	s.Seed.Terms(shop, "1.0")
	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	csv, problem := owner.ExportProjectLegalAcceptances(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(strings.Contains(csv, "ana@example.com,terms,1.0"), true)
	s.Equal(owner.LastResponse().Header.Get("Content-Type"), "text/csv")

	_, problem = ana.ExportProjectLegalAcceptances(shop.ID, "terms")
	s.IsProblem(problem, authz.ErrInsufficientRole)
}

// Whoever writes a draft sees its email first, and nobody else gets it.
func (s *LegalDocuments) TestTheTestEmailOfADraft() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.User("ana", shop)
	draft := models.SaveLegalDraftInput{Change: models.LegalMajor, Summary: new("Changed."), Content: "one"}
	_, problem := owner.SaveProjectLegalDraft(shop.ID, "terms", draft)
	s.NoProblem(problem)

	problem = owner.SendProjectLegalTestEmail(shop.ID, "terms")
	s.NoProblem(problem)
	s.Jobs.Work(s)
	s.Equal(s.Mail.One(s).IsTo("owner@example.com"), true)
}
