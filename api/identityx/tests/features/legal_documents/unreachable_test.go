package legal_documents_test

import (
	"strings"
	"time"

	"IdentityX/models"
)

func (s *LegalDocuments) TestAnAnnouncementWaitsForTheMailServer() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.User("ana", shop)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(1)}

	s.Mail.Down()
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Jobs.Work(s)

	s.Mail.Up()
	s.wait(5 * time.Minute)
	s.Equal(len(s.Mail.To(s, "ana@example.com")), 1)
	s.Equal(len(s.told(owner, models.NotificationLegalNoticeFailed)), 0)
}

// After about 9 hours without an answer, whoever published it is told.
func (s *LegalDocuments) TestAnAnnouncementThatNeverArrives() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.User("ana", shop)
	s.Seed.User("leo", shop)
	body := models.PublishLegalDocumentInput{Change: models.LegalMajor, Summary: "Changed.", Content: "one", AffectedUsers: new(2)}

	s.Mail.Down()
	_, problem := owner.PublishProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Jobs.Work(s)
	for range 8 {
		s.wait(time.Hour)
	}
	s.Equal(len(s.told(owner, models.NotificationLegalNoticeFailed)), 0)

	for range 8 {
		s.wait(time.Hour)
	}
	told := s.told(owner, models.NotificationLegalNoticeFailed)
	s.Equal(len(told), 1)
	s.Equal(strings.Contains(string(told[0].Payload), `"failed":2`), true)

	// It gave up, so the server coming back changes nothing.
	s.Mail.Up()
	s.wait(4 * time.Hour)
	s.Mail.Empty(s)
}

// wait lets time pass for the database and for the queue.
func (s *LegalDocuments) wait(d time.Duration) {
	s.Helper()
	s.DB.TimePasses(s, d)
	s.Jobs.Advance(s, d)
}
