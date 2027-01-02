package erasing_test

import (
	"testing"
	"time"

	"IdentityX/gen/client"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
	"lib/testing/apitest"
)

const day = 24 * time.Hour

type Erasing struct{ identityxtest.Suite }

func TestErasing(t *testing.T) { apitest.Run(t, new(Erasing)) }

// erase does the two jobs that erase.
func (s *Erasing) erase() {
	s.Helper()
	s.RunJob("purge_deactivated_actors")
	s.RunJob("erase_deleted")
}

// leave closes an account, and the projects that are theirs.
func (s *Erasing) leave(who *identityxtest.Person, projects ...string) {
	s.Helper()
	problem := who.PostDeactivate(client.DeactivateAccountRequest{ConfirmProjectNames: &projects})
	s.NoProblem(problem)
}

// publishTerms publishes the terms of a project, and a user accepts them.
func (s *Erasing) publishTerms(project models.Project, owner, user *identityxtest.Person) {
	s.Helper()
	terms := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "First.", Content: "Text", AffectedUsers: new(1)}
	_, problem := owner.PublishProjectLegalDocument(project.ID, "terms", terms)
	s.NoProblem(problem)
	_, problem = user.AcceptProjectLegalDocument(project.ID, "terms", client.AcceptLegalDocumentRequest{Version: "1.0"})
	s.NoProblem(problem)
}

// workOn does what an admin of a project with terms can, to it and to a user.
func (s *Erasing) workOn(project models.Project, admin, user *identityxtest.Person) {
	s.Helper()
	s.Seed.APIKey(project, admin)
	revision := models.SaveLegalDraftInput{Change: models.LegalRevision, Summary: new("A typo."), Content: "Texts"}
	draft, problem := admin.SaveProjectLegalDraft(project.ID, "terms", revision)
	s.NoProblem(problem)
	schedule := models.ScheduleLegalDraftInput{PublishOn: time.Now().Add(90 * day).Format(time.DateOnly), Hash: draft.Hash}
	_, problem = admin.ScheduleProjectLegalDraft(project.ID, "terms", schedule)
	s.NoProblem(problem)
	invitation := models.CreateProjectInvitationInput{Email: "guest@example.com", Role: models.InvitationRoleAdmin}
	_, problem = admin.CreateProjectInvitation(project.ID, invitation)
	s.NoProblem(problem)
	_, problem = admin.BanProjectUser(project.ID, user.ID, client.BanRequest{Reason: "Broke the rules."})
	s.NoProblem(problem)
}

// moderate does what the platform can about a project that somebody reported.
func (s *Erasing) moderate(project models.Project, staff *identityxtest.Person) {
	s.Helper()
	report := models.ReportProjectInput{ProjectID: &project.ID, Reason: models.ReportScam}
	problem := s.Nobody().ReportProject(report)
	s.NoProblem(problem)
	reports, problem := staff.ListReports()
	s.NoProblem(problem)
	_, problem = staff.HandleReport(reports.Items[0].ID, models.HandleReportInput{Status: models.ReportResolved})
	s.NoProblem(problem)
	_, problem = staff.WarnProject(project.ID, client.WarnProjectRequest{Reason: "Scam."})
	s.NoProblem(problem)
	_, problem = staff.BanProject(project.ID, client.BanRequest{Reason: "Scam."})
	s.NoProblem(problem)
}
