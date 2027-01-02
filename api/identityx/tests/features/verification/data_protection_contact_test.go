package verification_test

import (
	"IdentityX/gen/errs"
	"IdentityX/models"
)

// It's public with the privacy policy, and nowhere else.
func (s *Verification) TestTheContactIsInThePrivacyPolicy() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	contact := models.DataProtectionContact{Name: "Ana Example", Email: "privacy@example.com"}
	s.publish(shop, owner, models.LegalTerms)
	s.publish(shop, owner, models.LegalPrivacyPolicy)

	body := models.SetDataProtectionContactInput{Name: " Ana  Example ", Email: " privacy@example.com "}
	project, problem := owner.SetDataProtectionContact(shop.ID, body)
	s.NoProblem(problem)
	s.Equal(project.DataProtectionContact, &contact)

	anyone := s.Nobody()
	policy, problem := anyone.GetProjectLegalDocument(shop.ID, "privacy_policy")
	s.NoProblem(problem)
	s.Equal(policy.DataProtectionContact, &contact)
	version, problem := anyone.GetProjectLegalDocumentVersion(shop.ID, "privacy_policy", "1.0")
	s.NoProblem(problem)
	s.Equal(version.DataProtectionContact, &contact)

	_, problem = anyone.GetProjectLegalDocument(shop.ID, "terms")
	s.NoProblem(problem)
	s.HasNoField(anyone.LastResponse(), "data_protection_contact")
	_, problem = anyone.ListProjectLegalDocumentVersions(shop.ID, "privacy_policy")
	s.NoProblem(problem)
	s.HasNoField(anyone.LastResponse(), "data_protection_contact")
	_, problem = anyone.GetListedProject(shop.ID)
	s.NoProblem(problem)
	s.HasNoField(anyone.LastResponse(), "data_protection_contact")
	s.Equal(s.DB.Count(s, `audit_log a WHERE a::text LIKE '%privacy@example.com%' OR a::text LIKE '%Ana Example%'`), 0)
}

func (s *Verification) TestAContactNeedsANameAndAnEmail() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)

	noName := models.SetDataProtectionContactInput{Name: " ", Email: "privacy@example.com"}
	_, problem := owner.SetDataProtectionContact(shop.ID, noName)
	s.IsProblem(problem, errs.ErrInvalidDataProtectionContact)
	noEmail := models.SetDataProtectionContactInput{Name: "Ana", Email: "Ana <privacy@example.com>"}
	_, problem = owner.SetDataProtectionContact(shop.ID, noEmail)
	s.IsProblem(problem, errs.ErrInvalidDataProtectionContact)
}

// The documents of a deleted project stay, without the contact.
func (s *Verification) TestTheContactGoesWithTheProject() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.meet(shop, owner, models.RequiresPrivacyPolicy)
	s.meet(shop, owner, models.RequiresDataProtectionContact)

	problem := owner.DeleteProject(shop.ID)
	s.NoProblem(problem)
	policy, problem := s.Nobody().GetProjectLegalDocument(shop.ID, "privacy_policy")
	s.NoProblem(problem)
	s.Equal(policy.DataProtectionContact == nil, true)
	s.Equal(s.DB.Count(s, `projects WHERE data_protection_name IS NOT NULL OR data_protection_email IS NOT NULL`), 0)
}
