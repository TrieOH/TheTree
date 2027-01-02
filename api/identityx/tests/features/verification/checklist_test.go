package verification_test

import (
	"strings"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
)

func (s *Verification) TestANewProjectMeetsNothing() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)

	s.Equal(s.missing(shop, owner), requirements)
	checklist, problem := owner.GetProjectVerification(shop.ID)
	s.NoProblem(problem)
	s.Equal(checklist.Users, 0)
	s.Equal(checklist.UserLimit, 50)
	s.Equal(checklist.SignUpsOpen, true)
	s.Equal(checklist.Grace == nil, true)
}

// With all the others, a project still isn't verified without this one.
func (s *Verification) TestEveryRequirementCounts() {
	for _, last := range requirements {
		name := strings.ReplaceAll(string(last), "_", "")
		owner := s.Seed.Person(name)
		project := s.Seed.Project(name, owner)
		for _, requirement := range requirements {
			if requirement != last {
				s.meet(project, owner, requirement)
			}
		}
		s.Equal(s.missing(project, owner), []models.ProjectRequirement{last})
		page, problem := s.Nobody().GetListedProject(project.ID)
		s.NoProblem(problem)
		s.Equal(page.Verified, false)

		s.meet(project, owner, last)
		s.Equal(len(s.missing(project, owner)), 0)
		page, problem = s.Nobody().GetListedProject(project.ID)
		s.NoProblem(problem)
		s.Equal(page.Verified, true)
	}
}

// A new major asks the owner again, as soon as it's published.
func (s *Verification) TestTheAgreementOfAnOlderProject() {
	owner := s.Seed.Person("owner")
	shop := s.verifiedProject(owner)
	older := s.Seed.Person("older")
	blog := s.Seed.Project("blog", older)
	s.Seed.BeforeTheAgreement(blog)
	s.Equal(len(s.missing(blog, older)), len(requirements)-1)

	s.Seed.Agreement("2.0")
	s.Equal(s.missing(shop, owner), []models.ProjectRequirement{models.RequiresAgreement})
	s.Equal(s.missing(blog, older), requirements)

	accept := client.AcceptLegalDocumentRequest{Version: "2.0"}
	_, problem := owner.AcceptPlatformLegalDocument("project_agreement", accept)
	s.NoProblem(problem)
	s.Equal(len(s.missing(shop, owner)), 0)
}

func (s *Verification) TestASuperAdminNeedsNoAgreement() {
	boss := s.Seed.SuperAdmin("boss")
	shop := s.Seed.Project("shop", boss)

	s.Equal(s.missing(shop, boss), requirements[:len(requirements)-1])
}

func (s *Verification) TestWhoSeesTheChecklist() {
	owner, admin, member := s.Seed.Person("owner"), s.Seed.Person("admin"), s.Seed.Person("member")
	shop := s.Seed.Project("shop", owner, member)
	s.Seed.ProjectAdmin(shop, admin)
	user := s.Seed.User("ana", shop)

	checklist, problem := admin.GetProjectVerification(shop.ID)
	s.NoProblem(problem)
	s.Equal(checklist.Users, 1)

	_, problem = member.GetProjectVerification(shop.ID)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = s.Seed.Person("stranger").GetProjectVerification(shop.ID)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = s.Seed.SuperAdmin("boss").GetProjectVerification(shop.ID)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = user.GetProjectVerification(shop.ID)
	s.IsProblem(problem, errs.ErrPlatformOnly)
	_, problem = s.Nobody().GetProjectVerification(shop.ID)
	s.IsProblem(problem, httpserver.ErrNoCredentials)

	// Nor does a member change what is on it.
	contact := models.SetDataProtectionContactInput{Name: "Ana", Email: "privacy@example.com"}
	_, problem = member.SetDataProtectionContact(shop.ID, contact)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	problem = member.RemoveDataProtectionContact(shop.ID)
	s.IsProblem(problem, authz.ErrInsufficientRole)
	problem = member.SendSupportEmailConfirmation(shop.ID)
	s.IsProblem(problem, authz.ErrInsufficientRole)
}

// A withdrawn document doesn't count, though everybody can still read it.
func (s *Verification) TestWithdrawingADocument() {
	owner := s.Seed.Person("owner")
	shop := s.verifiedProject(owner)

	_, problem := owner.WithdrawProjectLegalDocument(shop.ID, "terms", "1.0")
	s.NoProblem(problem)
	_, problem = owner.WithdrawProjectLegalDocument(shop.ID, "privacy_policy", "1.0")
	s.NoProblem(problem)
	s.Equal(s.missing(shop, owner), []models.ProjectRequirement{models.RequiresTerms, models.RequiresPrivacyPolicy})
}

// The directory says who is verified, so its pages go when that changes.
func (s *Verification) TestTheDirectoryIsPurged() {
	owner := s.Seed.Person("owner")
	shop := s.verifiedProject(owner)
	anyone := s.Nobody()
	directory, problem := anyone.ListListedProjects()
	s.NoProblem(problem)
	s.Equal(len(directory.Items), 1)
	s.Equal(directory.Items[0].Verified, true)
	page := anyone.LastResponse()

	_, problem = owner.WithdrawProjectLegalDocument(shop.ID, "terms", "1.0")
	s.NoProblem(problem)
	s.IsPurgedBy(page, owner.LastResponse())
	s.meet(shop, owner, models.RequiresTerms)
	s.IsPurgedBy(page, owner.LastResponse())

	// A revision changes nothing there.
	revision := models.PublishLegalDocumentInput{Change: models.LegalRevision, Summary: "Typo.", Content: "Better text"}
	_, problem = owner.PublishProjectLegalDocument(shop.ID, "terms", revision)
	s.NoProblem(problem)
	purged := owner.LastResponse().Header.Get(httpcache.PurgeHeader)
	s.Equal(strings.Contains(purged, cachetags.Directory), false)
}
