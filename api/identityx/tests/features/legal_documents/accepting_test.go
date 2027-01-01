package legal_documents_test

import (
	"strings"
	"time"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/gen/openapi"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/jobs"
)

func (s *LegalDocuments) TestUserAcceptsTheTerms() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	ana := s.Seed.User("ana", shop)
	terms := s.Seed.Terms(shop, "1.0")
	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}

	acceptance, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Equal(acceptance.ActorID, ana.ID)
	s.Equal(acceptance.Version.String(), "1.0")
	s.Equal(acceptance.ContentHash, terms.ContentHash)
	s.Equal(acceptance.Source, models.LegalAcceptedSignedIn)

	// The first record stands.
	again, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Equal(again, acceptance)
}

// Who read an older revision accepted the same major.
func (s *LegalDocuments) TestAnOlderMajorIsOutdated() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	ana := s.Seed.User("ana", shop)
	s.Seed.Terms(shop, "1.0")
	s.Seed.Terms(shop, "2.0")
	s.Seed.Terms(shop, "2.1")

	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, &errs.LegalVersionOutdatedError{Document: "terms", CurrentVersion: "2.1"})

	body.Version = "2.0"
	acceptance, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.Equal(acceptance.Version.String(), "2.0")
}

func (s *LegalDocuments) TestOnlyTheProjectsUsersAcceptItsTerms() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	s.Seed.Terms(shop, "1.0")
	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}

	_, problem := owner.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, errs.ErrActorNotInProject)

	_, problem = s.Seed.Server(shop, owner).AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.IsProblem(problem, httpserver.ErrMissingBearer)

	_, problem = ana.AcceptPlatformLegalDocument("terms", body)
	s.IsProblem(problem, errs.ErrActorNotInProject)

	acceptances, problem := owner.ListProjectLegalAcceptances(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(len(acceptances), 0)
}

// The platform's agreement is in Portuguese and English, and its terms only in
// Portuguese.
func (s *LegalDocuments) TestAcceptingInALanguage() {
	ana := s.Seed.Person("ana")
	bia := s.Seed.Person("bia")
	admin := s.Seed.Admin("admin")
	agreement, problem := ana.GetPlatformLegalDocument("project_agreement")
	s.NoProblem(problem)
	portuguese, _ := agreement.In(models.LegalPortuguese)
	english, _ := agreement.In(models.LegalEnglish)

	body := openapi.AcceptLegalDocumentRequest{Version: "1.0", Language: new(openapi.LegalLanguage("en"))}
	acceptance, problem := ana.AcceptPlatformLegalDocument("project_agreement", body)
	s.NoProblem(problem)
	s.Equal(acceptance.Language, models.LegalEnglish)
	s.Equal(acceptance.ContentHash, english.ContentHash)

	_, problem = ana.AcceptPlatformLegalDocument("terms", body)
	s.IsProblem(problem, errs.ErrLegalLanguageUnavailable)

	body.Language = nil
	acceptance, problem = bia.AcceptPlatformLegalDocument("project_agreement", body)
	s.NoProblem(problem)
	s.Equal(acceptance.Language, models.LegalPortuguese)
	s.Equal(acceptance.ContentHash, portuguese.ContentHash)

	// It's on record with the text they read.
	csv, problem := admin.ExportPlatformLegalAcceptances("project_agreement")
	s.NoProblem(problem)
	s.Equal(strings.Contains(csv, "ana@example.com,project_agreement,1.0,en,"+english.ContentHash), true)
	s.Equal(strings.Contains(csv, "bia@example.com,project_agreement,1.0,pt,"+portuguese.ContentHash), true)

	export, problem := ana.GetMyDataExport()
	s.NoProblem(problem)
	s.Equal(len(export.LegalAcceptances), 1)
	s.Equal(export.LegalAcceptances[0].Language, models.LegalEnglish)
	s.Equal(export.LegalAcceptances[0].ContentHash, english.ContentHash)
}

// What's kept as proof.

// The project's server may say the IP of its users. Another project's may not.
func (s *LegalDocuments) TestAnAcceptanceKeepsWhereItCameFrom() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	bank := s.Seed.Project("bank", owner)
	ana := s.Seed.User("ana", shop)
	leo := s.Seed.User("leo", shop)
	s.Seed.Terms(shop, "1.0")
	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}

	phone := client.New(ana.With("User-Agent", "Phone").With("X-Client-IP", "198.51.100.4").With("X-Client-IP-Key", s.Seed.APIKey(shop, owner)))
	_, problem := phone.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	// Accepting again from somewhere else changes nothing.
	laptop := client.New(ana.With("User-Agent", "Laptop"))
	_, problem = laptop.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	export, problem := ana.GetMyDataExport()
	s.NoProblem(problem)
	s.Equal(len(export.LegalAcceptances), 1)
	s.Equal(export.LegalAcceptances[0].IP, new("198.51.100.4"))
	s.Equal(export.LegalAcceptances[0].UserAgent, new("Phone"))

	lying := client.New(leo.With("X-Client-IP", "198.51.100.4").With("X-Client-IP-Key", s.Seed.APIKey(bank, owner)))
	_, problem = lying.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	export, problem = leo.GetMyDataExport()
	s.NoProblem(problem)
	s.Equal(export.LegalAcceptances[0].IP, new("192.0.2.1"))
}

func (s *LegalDocuments) TestAnAcceptanceNeverChanges() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	ana := s.Seed.User("ana", shop)
	s.Seed.Terms(shop, "1.0")
	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	s.DB.Refuses(
		s,
		`UPDATE legal_acceptances SET accepted_at = NOW() - INTERVAL '1 day'`,
		`UPDATE legal_acceptances SET content_hash = 'x'`,
		`UPDATE legal_acceptances SET source = 'sign_up'`,
		`UPDATE legal_acceptances SET email_hash = 'x'`,
		`UPDATE legal_acceptances SET language = 'en'`,
		`UPDATE legal_acceptances SET actor_id = uuidv7()`,
		`UPDATE legal_acceptances SET ip = NULL`,
		`UPDATE legal_acceptances SET user_agent = 'B'`,
		`DELETE FROM legal_acceptances`,
	)

	// Not even when the account is gone.
	s.leave(ana)
	s.DB.Refuses(
		s,
		`UPDATE legal_acceptances SET account_deleted_at = NOW() - INTERVAL '20 years'`,
		`UPDATE legal_acceptances SET ip = '198.51.100.9'`,
	)
}

// How long it's kept.

// leave deactivates an account, and erases it a month later with the projects
// that are theirs.
func (s *LegalDocuments) leave(who *identityxtest.Person, projects ...string) {
	s.Helper()
	body := openapi.DeactivateAccountRequest{ConfirmProjectNames: &projects}
	problem := who.PostDeactivate(body)
	s.NoProblem(problem)
	s.DB.TimePasses(s, 31*day)
	s.Equal(s.Jobs.Run(s, "purge_deactivated_actors", nil), jobs.Done)
}

func (s *LegalDocuments) TestAcceptancesOutliveTheAccount() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	terms := s.Seed.Terms(shop, "1.0")
	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	s.leave(ana)

	acceptances, problem := owner.ListProjectLegalAcceptances(shop.ID, "terms")
	s.NoProblem(problem)
	s.Equal(len(acceptances), 1)
	s.Equal(acceptances[0].ActorID, ana.ID)
	s.Equal(acceptances[0].ActorEmail, (*string)(nil))
	s.Equal(acceptances[0].ContentHash, terms.ContentHash)

	// Only hashes of their email stay: when they accepted, and the last one.
	email := testsetup.Hasher.Email("ana@example.com")
	s.Equal(s.DB.Count(s, `legal_acceptances WHERE actor_id = $1 AND email_hash = $2 AND last_email_hash = $2`, ana.ID, email), 1)
}

func (s *LegalDocuments) TestAcceptancesOutliveTheProject() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	ana := s.Seed.User("ana", shop)
	terms := s.Seed.Terms(shop, "1.0")
	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)

	s.leave(owner, "shop")

	s.Equal(s.DB.Count(s, `projects WHERE id = $1`, shop.ID), 0)
	s.Equal(s.DB.Count(s, `legal_acceptances WHERE actor_id = $1 AND account_deleted_at IS NOT NULL`, ana.ID), 1)
	s.Equal(s.DB.Count(s, `legal_documents WHERE id = $1`, terms.ID), 1)
}

// After the account is gone, where it was accepted from is kept for 5 years,
// and that it was accepted for 10.
func (s *LegalDocuments) TestAcceptancesAreForgotten() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	ana := s.Seed.User("ana", shop)
	bia := s.Seed.User("bia", shop)
	s.Seed.Terms(shop, "1.0")
	body := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem := ana.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	_, problem = bia.AcceptProjectLegalDocument(shop.ID, "terms", body)
	s.NoProblem(problem)
	s.leave(ana)

	const kept, withClient = `legal_acceptances WHERE actor_id = $1`, `legal_acceptances WHERE actor_id = $1 AND ip IS NOT NULL`
	for _, after := range []struct {
		passes           time.Duration
		kept, withClient int
	}{
		{passes: 5 * 365 * day, kept: 1, withClient: 1}, // leap days are missing
		{passes: 3 * day, kept: 1, withClient: 0},
		{passes: 5*365*day - 3*day, kept: 1, withClient: 0},
		{passes: 4 * day, kept: 0, withClient: 0},
	} {
		s.DB.TimePasses(s, after.passes)
		s.Equal(s.Jobs.Run(s, "cleanup_legal_acceptances", nil), jobs.Done)
		s.Equal(s.DB.Count(s, kept, ana.ID), after.kept)
		s.Equal(s.DB.Count(s, withClient, ana.ID), after.withClient)
	}

	// Bia still has her account.
	s.Equal(s.DB.Count(s, withClient, bia.ID), 1)
}
