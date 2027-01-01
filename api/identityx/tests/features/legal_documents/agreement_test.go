package legal_documents_test

import (
	"strings"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/gen/openapi"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
)

// Whoever owns a project accepts the platform's agreement. It isn't one of the
// documents that an account or a project has.
func (s *LegalDocuments) TestTheAgreementIsOnlyThePlatforms() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))

	_, problem := s.Nobody().GetProjectLegalDocument(shop.ID, "project_agreement")
	s.IsProblem(problem, errs.ErrInvalidLegalDocumentKind)

	ticks := []models.DocumentTick{{Document: models.LegalProjectAgreement, Version: "1.0", Accepted: true}}
	body := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password, Documents: ticks}
	problem = s.Nobody().PostRegister(body)
	s.IsProblem(problem, errs.ErrInvalidLegalDocumentKind)
}

// Where a project stands.

func (s *LegalDocuments) TestAProjectWhoseOwnerDidntAccept() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.User("ana", shop)
	login := models.IDXLoginInput{Email: "ana@example.com", Password: identityxtest.Password}
	in := openapi.PostLoginParams{ProjectId: &shop.ID}

	agreement, problem := owner.GetProjectAgreement(shop.ID)
	s.NoProblem(problem)
	s.Equal(agreement.State, models.AgreementPending)

	s.DB.TimePasses(s, 31*day)
	agreement, problem = owner.GetProjectAgreement(shop.ID)
	s.NoProblem(problem)
	s.Equal(agreement.State, models.AgreementOverdue)

	// The switch is off, so it closes nothing.
	s.Equal(agreement.SignInBlocked, false)
	_, problem = s.Nobody().PostLogin(login, in)
	s.NoProblem(problem)
}

// A project from before the agreement counts as having accepted its first major.
func (s *LegalDocuments) TestAProjectFromBeforeTheAgreement() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.BeforeTheAgreement(shop)
	s.DB.TimePasses(s, 31*day)

	agreement, problem := owner.GetProjectAgreement(shop.ID)
	s.NoProblem(problem)
	s.Equal(agreement.State, models.AgreementMigrated)

	// Nobody made up an acceptance for it.
	export, problem := owner.GetMyDataExport()
	s.NoProblem(problem)
	s.Equal(len(export.LegalAcceptances), 0)

	s.Seed.Agreement("2.0")
	agreement, problem = owner.GetProjectAgreement(shop.ID)
	s.NoProblem(problem)
	s.Equal(agreement.State, models.AgreementPending)

	s.DB.TimePasses(s, 31*day)
	agreement, problem = owner.GetProjectAgreement(shop.ID)
	s.NoProblem(problem)
	s.Equal(agreement.State, models.AgreementOverdue)
}

// A late owner closes their project to sign-ins, until they accept.

func (s *LegalRequired) TestALateOwnerClosesTheProject() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.User("ana", shop)
	login := models.IDXLoginInput{Email: "ana@example.com", Password: identityxtest.Password}
	in := openapi.PostLoginParams{ProjectId: &shop.ID}
	session, problem := s.Nobody().PostLogin(login, in)
	s.NoProblem(problem)
	s.Seed.Agreement("2.0")
	s.DB.TimePasses(s, 31*day)

	agreement, problem := owner.GetProjectAgreement(shop.ID)
	s.NoProblem(problem)
	s.Equal(agreement.State, models.AgreementOverdue)
	s.Equal(agreement.SignInBlocked, true)

	_, problem = s.Nobody().PostLogin(login, in)
	s.IsProblem(problem, &errs.ProjectAgreementOverdueError{})
	_, problem = s.Nobody().PostRefresh(session.RefreshToken)
	s.IsProblem(problem, &errs.ProjectAgreementOverdueError{})
	register := models.IDXRegisterInput{Email: "leo@example.com", Password: identityxtest.Password}
	problem = s.Nobody().PostRegister(register, openapi.PostRegisterParams{ProjectId: &shop.ID})
	s.IsProblem(problem, &errs.ProjectAgreementOverdueError{})

	// Without the password, nobody learns that.
	wrong := models.IDXLoginInput{Email: "ana@example.com", Password: "Wr0ngPassword!"}
	_, problem = s.Nobody().PostLogin(wrong, in)
	s.IsProblem(problem, errs.ErrInvalidCredentials)

	body := openapi.AcceptLegalDocumentRequest{Version: "2.0"}
	_, problem = owner.AcceptPlatformLegalDocument("project_agreement", body)
	s.NoProblem(problem)
	agreement, problem = owner.GetProjectAgreement(shop.ID)
	s.NoProblem(problem)
	s.Equal(agreement.State, models.AgreementAccepted)

	// It's open again, and nothing of what was refused left a trace.
	_, problem = s.Nobody().PostLogin(login, in)
	s.NoProblem(problem)
	_, problem = s.Nobody().PostRefresh(session.RefreshToken)
	s.NoProblem(problem)
	problem = s.Nobody().PostRegister(register, openapi.PostRegisterParams{ProjectId: &shop.ID})
	s.NoProblem(problem)
}

// Nor does it take a social login: of who has one, of who would link theirs, or
// of somebody new.
func (s *LegalRequired) TestAClosedProjectTakesNoSocialLogin() {
	google := s.withGoogle()
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.GoogleLogin(shop)
	s.Seed.User("leo", shop)
	google.As("ana", "ana@example.com")
	_, problem := s.SignInWithGoogle(shop)
	s.NoProblem(problem)
	s.Seed.Agreement("2.0")
	s.DB.TimePasses(s, 31*day)

	// Who has an account gets a token to take their data and leave.
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, &errs.ProjectAgreementOverdueError{})
	s.JSONEqual(problem.Extensions["data_access_expires_in"], `900`)
	google.As("leo", "leo@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, &errs.ProjectAgreementOverdueError{})
	s.JSONEqual(problem.Extensions["data_access_expires_in"], `900`)

	// Somebody new has nothing to take, and gets no account.
	google.As("bia", "bia@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, &errs.ProjectAgreementOverdueError{})
	s.JSONEqual(problem.Extensions["data_access_token"], `""`)
	s.Equal(s.DB.Count(s, `actors WHERE email = 'bia@example.com'`), 0)
}

// It closes the project, and not the owner's own account.
func (s *LegalRequired) TestALateOwnerStillSignsIn() {
	owner := s.Seed.Person("owner")
	s.Seed.Project("shop", owner)
	accept := openapi.AcceptLegalDocumentRequest{Version: "1.0"}
	_, problem := owner.AcceptPlatformLegalDocument("terms", accept)
	s.NoProblem(problem)
	_, problem = owner.AcceptPlatformLegalDocument("privacy_policy", accept)
	s.NoProblem(problem)
	s.Seed.Agreement("2.0")
	s.DB.TimePasses(s, 31*day)

	login := models.IDXLoginInput{Email: "owner@example.com", Password: identityxtest.Password}
	tokens, problem := s.Nobody().PostLogin(login)
	s.NoProblem(problem)
	owner.Client = client.New(s.As(tokens.AccessToken))
	_, problem = owner.ListMyNotifications()
	s.NoProblem(problem)

	// The agreement is in their list, after the two documents of everybody.
	mine, problem := owner.GetMyLegalDocuments()
	s.NoProblem(problem)
	s.Equal(mine.Blocked, false)
	s.Equal(len(mine.Items), 3)
	s.Equal(mine.Items[2].Kind, models.LegalProjectAgreement)
	s.Equal(mine.Items[2].CurrentVersion.String(), "2.0")
	s.Equal(mine.Items[2].NeedsAcceptance, true)
}

// Who can't sign in still gets a token to take their data and leave, and it's
// good for nothing else.
func (s *LegalRequired) TestLeavingAClosedProject() {
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.User("ana", shop)
	login := models.IDXLoginInput{Email: "ana@example.com", Password: identityxtest.Password}
	in := openapi.PostLoginParams{ProjectId: &shop.ID}
	s.Seed.Agreement("2.0")
	s.DB.TimePasses(s, 31*day)
	_, problem := s.Nobody().PostLogin(login, in)
	s.IsProblem(problem, &errs.ProjectAgreementOverdueError{})
	s.JSONEqual(problem.Extensions["data_access_expires_in"], `900`)
	token := strings.Trim(string(problem.Extensions["data_access_token"]), `"`)
	ana := client.New(s.As(token))

	_, problem = ana.ListMyNotifications()
	s.IsProblem(problem, errs.ErrInvalidToken)
	_, problem = ana.GetIntrospect()
	s.IsProblem(problem, errs.ErrInvalidToken)
	password := models.ChangePasswordInput{CurrentPassword: identityxtest.Password, NewPassword: "N3wPassw0rd!x"}
	problem = ana.PostChangePassword(password)
	s.IsProblem(problem, errs.ErrInvalidToken)

	export, problem := ana.GetMyDataExport()
	s.NoProblem(problem)
	s.Equal(export.Actor.Email, new("ana@example.com"))
	problem = ana.PostDeactivate(openapi.DeactivateAccountRequest{})
	s.NoProblem(problem)
	_, problem = ana.GetMyDataExport()
	s.IsProblem(problem, errs.ErrInvalidToken)

	// Signing in would bring the account back, so a refused one must not.
	_, problem = s.Nobody().PostLogin(login, in)
	s.IsProblem(problem, &errs.ProjectAgreementOverdueError{})
	s.Equal(s.DB.Count(s, `actors WHERE email = 'ana@example.com' AND deactivated_at IS NOT NULL`), 1)
}

func (s *LegalRequired) TestASuperAdminsProjectIsNeverClosed() {
	boss := s.Seed.Admin("boss")
	shop := s.Seed.Project("shop", boss)
	s.Seed.User("ana", shop)
	login := models.IDXLoginInput{Email: "ana@example.com", Password: identityxtest.Password}
	in := openapi.PostLoginParams{ProjectId: &shop.ID}
	s.Seed.Agreement("2.0")
	s.DB.TimePasses(s, 31*day)

	agreement, problem := boss.GetProjectAgreement(shop.ID)
	s.NoProblem(problem)
	s.Equal(agreement.State, models.AgreementExempt)
	_, problem = s.Nobody().PostLogin(login, in)
	s.NoProblem(problem)
}
