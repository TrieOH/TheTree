package verification_test

import (
	"net/http"
	"testing"
	"time"

	"IdentityX/gen/client"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
	"lib/testing/apitest"
)

const day = 24 * time.Hour

type Verification struct{ identityxtest.Suite }

func TestVerification(t *testing.T) { apitest.Run(t, new(Verification)) }

// requirements are all of them, in the order of the checklist.
var requirements = []models.ProjectRequirement{
	models.RequiresVerifiedDomain,
	models.RequiresTerms,
	models.RequiresPrivacyPolicy,
	models.RequiresLegalIdentity,
	models.RequiresSupportEmail,
	models.RequiresDataProtectionContact,
	models.RequiresAgreement,
}

// verifiedProject is a shop that meets every requirement. Nothing waits to be sent, and the
// inbox is empty.
func (s *Verification) verifiedProject(owner *identityxtest.Person) models.Project {
	s.Helper()
	project := s.Seed.Project("shop", owner)
	for _, requirement := range requirements {
		s.meet(project, owner, requirement)
	}
	s.Jobs.Work(s)
	s.Mail.Clean(s)
	return project
}

// meet gives a project one of the things it needs.
func (s *Verification) meet(project models.Project, owner *identityxtest.Person, requirement models.ProjectRequirement) {
	s.Helper()
	switch requirement {
	case models.RequiresVerifiedDomain:
		s.Seed.VerifiedDomain(project, project.BrandSlug+".example.com")
	case models.RequiresTerms:
		s.publish(project, owner, models.LegalTerms)
	case models.RequiresPrivacyPolicy:
		s.publish(project, owner, models.LegalPrivacyPolicy)
	case models.RequiresLegalIdentity:
		body := models.SetProjectLegalIdentityInput{LegalName: owner.Name, TaxID: "111.444.777-35"}
		// It answers with the tax ID masked, which the model can't read.
		problem := owner.Call(http.MethodPut, "/projects/"+project.ID.String()+"/legal-identity", body).Done()
		s.NoProblem(problem)
	case models.RequiresSupportEmail:
		s.setSupportEmail(project, owner, "help@example.com")
		problem := s.Nobody().ConfirmSupportEmail(s.supportEmailLink(project, owner, "help@example.com"))
		s.NoProblem(problem)
	case models.RequiresDataProtectionContact:
		body := models.SetDataProtectionContactInput{Name: "Ana", Email: "privacy@example.com"}
		_, problem := owner.SetDataProtectionContact(project.ID, body)
		s.NoProblem(problem)
	case models.RequiresAgreement:
		body := client.AcceptLegalDocumentRequest{Version: "1.0"}
		_, problem := owner.AcceptPlatformLegalDocument("project_agreement", body)
		s.NoProblem(problem)
	}
}

// publish publishes a major of a document, in a project without users.
func (s *Verification) publish(project models.Project, owner *identityxtest.Person, kind models.LegalDocumentKind) {
	s.Helper()
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "Text", AffectedUsers: new(0)}
	_, problem := owner.PublishProjectLegalDocument(project.ID, string(kind), body)
	s.NoProblem(problem)
}

// setSupportEmail changes only that. UpdateProject can't leave a field out.
func (s *Verification) setSupportEmail(project models.Project, owner *identityxtest.Person, email string) {
	s.Helper()
	body := apitest.Object{"support_email": email}
	problem := owner.Call(http.MethodPatch, "/projects/"+project.ID.String(), body).Done()
	s.NoProblem(problem)
}

// supportEmailLink asks for the link that confirms a project's support email,
// and gives what it sends.
func (s *Verification) supportEmailLink(project models.Project, owner *identityxtest.Person, email string) client.ConfirmSupportEmailRequest {
	s.Helper()
	problem := owner.SendSupportEmailConfirmation(project.ID)
	s.NoProblem(problem)
	return client.ConfirmSupportEmailRequest{Token: s.TokenSentTo(email)}
}

// missing is what a project's checklist says it still needs.
func (s *Verification) missing(project models.Project, owner *identityxtest.Person) []models.ProjectRequirement {
	s.Helper()
	checklist, problem := owner.GetProjectVerification(project.ID)
	s.NoProblem(problem)
	var missing []models.ProjectRequirement
	for _, requirement := range checklist.Requirements {
		if !requirement.Met {
			missing = append(missing, requirement.Requirement)
		}
	}
	s.Equal(checklist.Verified, len(missing) == 0)
	return missing
}

// told is how many notifications of a kind somebody has.
func (s *Verification) told(who *identityxtest.Person, kind string) int {
	s.Helper()
	list, problem := who.ListMyNotifications(client.ListMyNotificationsParams{Kind: &kind})
	s.NoProblem(problem)
	return len(list.Items)
}
