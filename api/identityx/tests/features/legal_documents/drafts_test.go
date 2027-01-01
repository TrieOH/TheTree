package legal_documents_test

import (
	"strings"
	"sync"
	"time"

	"IdentityX/gen/errs"
	"IdentityX/gen/openapi"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/jobs"
)

func inBrasilia(days int) string {
	return time.Now().In(models.Brasilia).AddDate(0, 0, days).Format(time.DateOnly)
}

func (s *LegalDocuments) TestDrafting() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	body := models.SaveLegalDraftInput{Change: models.LegalMajor, Summary: new("Changed."), Content: "one"}

	first, problem := owner.SaveProjectLegalDraft(shop.ID, "terms", body)
	s.NoProblem(problem)

	body.Content = "one, edited"
	edited, problem := owner.SaveProjectLegalDraft(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Equal(edited.Hash == first.Hash, false)

	draft, problem := owner.GetProjectLegalDraft(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(draft, edited)

	// Nobody else sees it.
	_, problem = ana.GetProjectLegalDraft(shop.ID, "terms")
	s.IsProblem(problem, authz.ErrInsufficientRole)
	_, problem = ana.GetProjectLegalDocument(shop.ID, "terms")
	s.IsProblem(problem, errs.ErrLegalDocumentNotFound)
}

func (s *LegalDocuments) TestAdminsDeleteADraft() {
	admin := s.Seed.Person("admin")
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.ProjectAdmin(shop, admin)
	body := models.SaveLegalDraftInput{Change: models.LegalMajor, Content: "one"}
	_, problem := admin.SaveProjectLegalDraft(shop.ID, "terms", body)
	s.NoProblem(problem)

	problem = admin.DeleteProjectLegalDraft(shop.ID, "terms")
	s.NoProblem(problem)

	problem = admin.DeleteProjectLegalDraft(shop.ID, "terms")
	s.IsProblem(problem, errs.ErrLegalDraftNotFound)
}

// Scheduling it.

// Scheduling a major is publishing it, so the owner does it, for the text they
// read and the people it reaches.
func (s *LegalDocuments) TestWhatCantBeScheduled() {
	owner := s.Seed.Person("owner")
	admin := s.Seed.Person("admin")
	shop := s.Seed.Project("shop", owner)
	s.Seed.ProjectAdmin(shop, admin)
	s.Seed.User("ana", shop)
	draft := models.SaveLegalDraftInput{Change: models.LegalMajor, Summary: new("Changed."), Content: "one"}
	first, problem := owner.SaveProjectLegalDraft(shop.ID, "terms", draft)
	s.NoProblem(problem)
	draft.Content = "one, edited"
	edited, problem := owner.SaveProjectLegalDraft(shop.ID, "terms", draft)
	s.NoProblem(problem)

	body := models.ScheduleLegalDraftInput{PublishOn: inBrasilia(2), Hash: first.Hash, AffectedUsers: new(1)}
	_, problem = owner.ScheduleProjectLegalDraft(shop.ID, "terms", body)
	s.IsProblem(problem, errs.ErrLegalDraftChanged)

	body.Hash = edited.Hash
	_, problem = admin.ScheduleProjectLegalDraft(shop.ID, "terms", body)
	s.IsProblem(problem, authz.ErrInsufficientRole)

	body.AffectedUsers = new(5)
	_, problem = owner.ScheduleProjectLegalDraft(shop.ID, "terms", body)
	s.IsProblem(problem, &errs.LegalAffectedUsersMismatchError{AffectedUsers: 1})

	for _, on := range []string{inBrasilia(0), "2020-01-01", "soon"} {
		body.PublishOn = on
		_, problem = owner.ScheduleProjectLegalDraft(shop.ID, "terms", body)
		s.IsProblem(problem, errs.ErrInvalidLegalPublishDay)
	}

	// Who tried to approve what is on record.
	action := openapi.ListProjectAuditLogParams{Action: new(models.AuditLegalDraftScheduled)}
	log, problem := owner.ListProjectAuditLog(shop.ID, action)
	s.NoProblem(problem)
	s.Equal(len(log.Items), 3)
	for _, entry := range log.Items {
		s.Equal(entry.Outcome, models.AuditFailure)
	}
}

// Any edit takes back what the owner approved.
func (s *LegalDocuments) TestEditingAScheduledDraft() {
	owner := s.Seed.Person("owner")
	admin := s.Seed.Person("admin")
	shop := s.Seed.Project("shop", owner)
	s.Seed.ProjectAdmin(shop, admin)
	s.schedule(owner, shop, 2)

	body := models.SaveLegalDraftInput{Change: models.LegalMajor, Summary: new("Changed."), Content: "one, by an admin"}
	draft, problem := admin.SaveProjectLegalDraft(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Equal(draft.PublishOn, (*string)(nil))
}

func (s *LegalDocuments) TestAdminsStopASchedule() {
	owner := s.Seed.Person("owner")
	admin := s.Seed.Person("admin")
	shop := s.Seed.Project("shop", owner)
	s.Seed.ProjectAdmin(shop, admin)
	s.schedule(owner, shop, 2)

	draft, problem := admin.UnscheduleProjectLegalDraft(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(draft.PublishOn, (*string)(nil))

	s.DB.TimePasses(s, 3*day)
	s.Equal(s.Jobs.Run(s, "legal_documents.daily", nil), jobs.Done)
	_, problem = s.Nobody().GetProjectLegalDocument(shop.ID, "terms")
	s.IsProblem(problem, errs.ErrLegalDocumentNotFound)
}

func (s *LegalDocuments) TestWhatHappensToADraftIsAudited() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.schedule(owner, shop, 2)
	_, problem := owner.UnscheduleProjectLegalDraft(shop.ID, "terms")
	s.NoProblem(problem)
	problem = owner.DeleteProjectLegalDraft(shop.ID, "terms")
	s.NoProblem(problem)

	for _, action := range []models.AuditAction{
		models.AuditLegalDraftSaved, models.AuditLegalDraftScheduled, models.AuditLegalDraftUnscheduled, models.AuditLegalDraftDeleted,
	} {
		log, problem := owner.ListProjectAuditLog(shop.ID, openapi.ListProjectAuditLogParams{Action: new(action)})
		s.NoProblem(problem)
		s.Equal(len(log.Items), 1)
		s.Equal(log.Items[0].Outcome, models.AuditSuccess)
		s.Equal(log.Items[0].ActorID, &owner.ID)
	}
}

// Its day.

// schedule schedules a draft of a project without users.
func (s *LegalDocuments) schedule(owner *identityxtest.Person, project models.Project, days int) {
	s.Helper()
	draft := models.SaveLegalDraftInput{Change: models.LegalMajor, Summary: new("Changed."), Content: "one"}
	saved, problem := owner.SaveProjectLegalDraft(project.ID, "terms", draft)
	s.NoProblem(problem)
	body := models.ScheduleLegalDraftInput{PublishOn: inBrasilia(days), Hash: saved.Hash, AffectedUsers: new(0)}
	scheduled, problem := owner.ScheduleProjectLegalDraft(project.ID, "terms", body)
	s.NoProblem(problem)
	s.Equal(scheduled.PublishOn, &body.PublishOn)
}

func (s *LegalDocuments) TestAScheduledDraftIsPublishedOnItsDay() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.schedule(owner, shop, 3)
	ana := s.Seed.User("ana", shop) // she came after it was scheduled

	s.DB.TimePasses(s, day)
	s.Equal(s.Jobs.Run(s, "legal_documents.daily", nil), jobs.Done)
	_, problem := ana.GetProjectLegalDocument(shop.ID, "terms")
	s.IsProblem(problem, errs.ErrLegalDocumentNotFound)

	// The job can run more than once at a time.
	s.DB.TimePasses(s, 2*day)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if got := s.Jobs.Run(s, "legal_documents.daily", nil); got != jobs.Done {
				s.Errorf("the daily run: %s", got)
			}
		})
	}
	wg.Wait()

	versions, problem := ana.ListProjectLegalDocumentVersions(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(len(versions), 1)
	s.Equal(versions[0].Version.String(), "1.0")
	s.Equal(versions[0].EffectiveAt.Sub(versions[0].PublishedAt).Round(time.Hour), 30*day)

	_, problem = owner.GetProjectLegalDraft(shop.ID, "terms")
	s.IsProblem(problem, errs.ErrLegalDraftNotFound)

	s.Jobs.Work(s)
	s.Equal(len(s.Mail.To(s, "ana@example.com")), 1)

	// The system published it, for who scheduled it.
	log, problem := owner.ListProjectAuditLog(shop.ID, openapi.ListProjectAuditLogParams{TargetId: &versions[0].ID})
	s.NoProblem(problem)
	s.Equal(len(log.Items), 1)
	s.Equal(log.Items[0].Action, models.AuditLegalDocumentPublished)
	s.Equal(log.Items[0].ActorKind, models.AuditActorSystem)
	s.Equal(strings.Contains(string(*log.Items[0].After), owner.ID.String()), true)
}

// A schedule is only as good as whoever made it, on the day.
func (s *LegalDocuments) TestAScheduledDraftOfWhoIsntTheOwnerAnymore() {
	owner := s.Seed.Person("owner")
	heir := s.Seed.Person("heir")
	shop := s.Seed.Project("shop", owner)
	s.schedule(owner, shop, 1)
	body := models.TransferProjectInput{TargetActorID: &heir.ID}
	_, problem := owner.TransferProject(shop.ID, body)
	s.NoProblem(problem)

	s.DB.TimePasses(s, day)
	s.Equal(s.Jobs.Run(s, "legal_documents.daily", nil), jobs.Done)
	s.Equal(s.Jobs.Run(s, "legal_documents.daily", nil), jobs.Done)

	_, problem = heir.GetProjectLegalDocument(shop.ID, "terms")
	s.IsProblem(problem, errs.ErrLegalDocumentNotFound)
	draft, problem := heir.GetProjectLegalDraft(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(draft.PublishOn, (*string)(nil))

	// The new owner is told once.
	told, problem := heir.ListMyNotifications(openapi.ListMyNotificationsParams{Kind: new(models.NotificationLegalUnscheduled)})
	s.NoProblem(problem)
	s.Equal(len(told.Items), 1)
	s.Equal(strings.Contains(string(told.Items[0].Payload), "not_allowed"), true)
}
