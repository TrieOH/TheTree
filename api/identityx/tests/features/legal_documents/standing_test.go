package legal_documents_test

import (
	"time"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/gen/openapi"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
)

// With the switch off.

func (s *LegalDocuments) TestNobodyIsHeld() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.Terms(shop, "1.0")
	s.DB.TimePasses(s, 31*day)
	ana := s.Seed.User("ana", shop)

	_, problem := ana.ListMyNotifications()
	s.NoProblem(problem)
	identity, problem := ana.GetIntrospect()
	s.NoProblem(problem)
	s.Equal(identity.LegalAcceptanceRequired, false)
}

// With it on.

func (s *LegalRequired) TestNobodyIsHeldBeforeTheDeadline() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.Terms(shop, "1.0")
	ana := s.Seed.User("ana", shop)

	_, problem := ana.ListMyNotifications()
	s.NoProblem(problem)
	mine, problem := ana.GetMyLegalDocuments()
	s.NoProblem(problem)
	s.Equal(mine.Blocked, false)
	s.Equal(len(mine.Items), 1)
	s.Equal(mine.Items[0].NeedsAcceptance, true)
}

// Accepting frees them at once, with the same token.
func (s *LegalRequired) TestWhoMissedTheDeadlineIsHeld() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.Terms(shop, "1.0")
	s.DB.TimePasses(s, 31*day)
	ana := s.Seed.User("ana", shop)

	_, problem := ana.ListMyNotifications()
	s.IsProblem(problem, &errs.LegalAcceptanceOverdueError{Documents: []string{"terms"}})
	s.JSONEqual(problem.Extensions["documents"], `["terms"]`)
	identity, problem := ana.GetIntrospect()
	s.NoProblem(problem)
	s.Equal(identity.LegalAcceptanceRequired, true)
	mine, problem := ana.GetMyLegalDocuments()
	s.NoProblem(problem)
	s.Equal(mine.Blocked, true)

	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem = ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	_, problem = ana.ListMyNotifications()
	s.NoProblem(problem)
}

func (s *LegalRequired) TestWhoIsHeldStillReadsTakesTheirDataAndLeaves() {
	s.DB.TimePasses(s, 31*day)
	ana := s.Seed.Person("ana")

	body := models.CreateOrganizationInput{Name: "Acme", Slug: "acme"}
	_, problem := ana.CreateOrganization(body)
	s.IsProblem(problem, &errs.LegalAcceptanceOverdueError{Documents: []string{"privacy_policy", "terms"}})

	_, problem = ana.GetPlatformLegalDocument("terms")
	s.NoProblem(problem)
	_, problem = ana.ListPlatformLegalDocumentVersions("terms")
	s.NoProblem(problem)
	_, problem = ana.GetMyLegalDocuments()
	s.NoProblem(problem)
	_, problem = ana.GetIntrospect()
	s.NoProblem(problem)
	_, problem = ana.GetMyDataExport()
	s.NoProblem(problem)
	problem = ana.PostDeactivate(openapi.DeactivateAccountRequest{})
	s.NoProblem(problem)

	problem = s.Seed.Person("bia").PostLogout()
	s.NoProblem(problem)
	problem = s.Seed.Person("leo").PostLogoutAll()
	s.NoProblem(problem)
}

// The deadline is in the token, so nobody has to sign in again to be held.
func (s *LegalRequired) TestATokenFromBeforeTheDeadline() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	terms := s.Seed.Terms(shop, "1.0")
	s.DB.TimePasses(s, 30*day-2*time.Second)
	ana := s.Seed.User("ana", shop)
	_, problem := ana.ListMyNotifications()
	s.NoProblem(problem)

	deadline := terms.EffectiveAt.Add(-30*day + 2*time.Second)
	time.Sleep(time.Until(deadline) + 50*time.Millisecond)
	_, problem = ana.ListMyNotifications()
	s.IsProblem(problem, &errs.LegalAcceptanceOverdueError{Documents: []string{"terms"}})
}

func (s *LegalRequired) TestRefreshingDoesntGetAroundIt() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.Terms(shop, "1.0")
	s.DB.TimePasses(s, 31*day)
	s.Seed.User("ana", shop)
	body := models.IDXLoginInput{Email: "ana@example.com", Password: identityxtest.Password}
	tokens, problem := s.Nobody().PostLogin(body, openapi.PostLoginParams{ProjectId: &shop.ID})
	s.NoProblem(problem)

	refreshed, problem := s.Nobody().PostRefresh(tokens.RefreshToken)
	s.NoProblem(problem)
	_, problem = client.New(s.As(refreshed.AccessToken)).ListMyNotifications()
	s.IsProblem(problem, &errs.LegalAcceptanceOverdueError{Documents: []string{"terms"}})
}

// Who accepted 1.0 has until 2.0 takes effect. Who didn't is already late, and
// 2.0 covers both.
func (s *LegalRequired) TestTheFirstMissedDeadlineCounts() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	ana := s.Seed.User("ana", shop)
	s.Seed.Terms(shop, "1.0")
	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.DB.TimePasses(s, 31*day)
	second := s.Seed.Terms(shop, "2.0")
	late := s.Seed.User("late", shop)

	mine, problem := ana.GetMyLegalDocuments()
	s.NoProblem(problem)
	s.Equal(mine.Blocked, false)
	s.Equal(mine.Items[0].AcceptedVersion.String(), "1.0")
	s.Equal(mine.Items[0].CurrentVersion.String(), "2.0")
	s.Equal(mine.Items[0].NeedsAcceptance, true)
	s.Equal(mine.Items[0].Deadline.Equal(second.EffectiveAt), true)

	_, problem = late.ListMyNotifications()
	s.IsProblem(problem, &errs.LegalAcceptanceOverdueError{Documents: []string{"terms"}})
	body.Version = "2.0"
	_, problem = late.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	mine, problem = late.GetMyLegalDocuments()
	s.NoProblem(problem)
	s.Equal(mine.Blocked, false)
	s.Equal(mine.Items[0].NeedsAcceptance, false)
}

// Nobody asks a server or a super admin to accept.
func (s *LegalRequired) TestWhoHasNothingToAccept() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	server := s.Seed.Server(shop, owner)
	s.Seed.Terms(shop, "1.0")
	s.Seed.Admin("admin")
	s.DB.TimePasses(s, 31*day)

	_, problem := server.ListActors(shop.ID)
	s.NoProblem(problem)

	body := models.IDXLoginInput{Email: "admin@example.com", Password: identityxtest.Password}
	tokens, problem := s.Nobody().PostLogin(body)
	s.NoProblem(problem)
	admin := client.New(s.As(tokens.AccessToken))
	_, problem = admin.ListMyNotifications()
	s.NoProblem(problem)
	mine, problem := admin.GetMyLegalDocuments()
	s.NoProblem(problem)
	s.Equal(mine.Blocked, false)
	for _, document := range mine.Items {
		s.Equal(document.NeedsAcceptance, false)
	}
}
