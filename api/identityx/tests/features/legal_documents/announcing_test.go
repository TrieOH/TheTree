package legal_documents_test

import (
	"strings"
	"sync"
	"time"
	"uuid"

	"IdentityX/gen/openapi"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

func (s *LegalDocuments) TestAMajorIsAnnounced() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.Server(shop, owner)
	s.leave(s.Seed.User("gone", shop))
	ana := s.Seed.User("ana", shop)
	leo := s.Seed.User("leo", shop)

	// Only the two people who are still there.
	content := "# Rules\n\nBe **nice**.<script>alert(1)</script>"
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: content, AffectedUsers: new(2)}
	major, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	for _, who := range []*identityxtest.Person{ana, leo} {
		told := s.told(who, models.NotificationLegalPublished)
		s.Equal(len(told), 1)
		s.Equal(told[0].ReferenceID, &major.ID)
	}

	// Before the emails go out, one leaves and one comes.
	problem = leo.PostDeactivate(openapi.DeactivateAccountRequest{})
	s.NoProblem(problem)
	late := s.Seed.User("late", shop)
	s.Jobs.Work(s)

	email := s.Mail.One(s)
	s.Equal(email.IsTo("ana@example.com"), true)
	s.Equal(email.Subject, "Changes to our Terms of Service")
	s.Equal(strings.Contains(email.HTML, "<strong>nice</strong>"), true)
	s.Equal(strings.Contains(email.HTML, "<script>"), false)
	s.Equal(len(s.told(late, models.NotificationLegalPublished)), 0)
}

// The queue can deliver a job again, and while it still runs.
func (s *LegalDocuments) TestAnAnnouncementIsSentOnce() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.User("ana", shop)
	s.Seed.User("leo", shop)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(2)}
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	notices := jobstest.Args[models.LegalNoticeJob](s, s.Jobs.Take(), "legal_notice.send")
	s.Equal(len(notices), 1)

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if got := s.Jobs.Run(s, "legal_notice.send", notices[0]); got != jobs.Done {
				s.Errorf("send the notice: %s", got)
			}
		})
	}
	wg.Wait()
	s.Equal(s.Jobs.Run(s, "legal_notice.send", notices[0]), jobs.Done)

	s.Equal(len(s.Mail.To(s, "ana@example.com")), 1)
	s.Equal(len(s.Mail.To(s, "leo@example.com")), 1)
}

func (s *LegalDocuments) TestANoticeThatDoesntExist() {
	notice := models.LegalNoticeJob{DocumentID: uuid.New(), Purpose: models.LegalAnnouncement}
	s.Equal(s.Jobs.Run(s, "legal_notice.send", notice), jobs.Drop)
}

// Who hasn't accepted a major is reminded once, 5 days before it takes effect.
// A day is Brasilia's, so the hour doesn't matter.
func (s *LegalDocuments) TestReminding() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	accepted := s.Seed.User("accepted", shop)
	paused := s.Seed.User("paused", shop)
	lastMinute := s.Seed.User("lastminute", shop)

	y, m, d := time.Now().Add(time.Hour).In(models.Brasilia).Date() // the daily run counts a day an hour early
	in31Days := new(time.Date(y, m, d+31, 23, 59, 0, 0, models.Brasilia))
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(4), EffectiveAt: in31Days}
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Jobs.Work(s)
	s.Mail.Clean(s)

	accept := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem = accepted.AcceptProjectLegalDocument(shop.ID, "terms", accept)
	s.NoProblem(problem)
	problem = paused.PostDeactivate(openapi.DeactivateAccountRequest{})
	s.NoProblem(problem)

	s.DB.TimePasses(s, 25*day)
	s.Equal(s.Jobs.Run(s, "legal_documents.daily", nil), jobs.Done)
	s.Jobs.Work(s)
	s.Equal(len(s.Mail.To(s, "ana@example.com")), 0)

	// Somebody accepts before the emails go out.
	s.DB.TimePasses(s, day)
	s.Equal(s.Jobs.Run(s, "legal_documents.daily", nil), jobs.Done)
	_, problem = lastMinute.AcceptProjectLegalDocument(shop.ID, "terms", accept)
	s.NoProblem(problem)
	s.Jobs.Work(s)

	emails := s.Mail.To(s, "ana@example.com")
	s.Equal(len(emails), 1)
	s.Equal(emails[0].Subject, "Please accept our Terms of Service")
	s.Equal(len(s.Mail.To(s, "accepted@example.com")), 0)
	s.Equal(len(s.Mail.To(s, "paused@example.com")), 0)
	s.Equal(len(s.Mail.To(s, "lastminute@example.com")), 0)
	s.Equal(len(s.told(ana, models.NotificationLegalPublished)), 1) // only the announcement

	s.DB.TimePasses(s, day)
	s.Equal(s.Jobs.Run(s, "legal_documents.daily", nil), jobs.Done)
	s.Jobs.Work(s)
	s.Equal(len(s.Mail.To(s, "ana@example.com")), 1)
}

// told is what somebody was told of a kind.
func (s *LegalDocuments) told(who *identityxtest.Person, kind string) []models.Notification {
	s.Helper()
	list, problem := who.ListMyNotifications(openapi.ListMyNotificationsParams{Kind: &kind})
	s.NoProblem(problem)
	return list.Items
}
