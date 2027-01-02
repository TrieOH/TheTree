package oauth_providers_test

import (
	"time"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
	"lib/oauth"
)

func (s *OAuthProviders) TestSigningUp() {
	google := s.WithGoogle(s.Config())
	s.Seed.SuperAdmin("admin")
	google.As("ana", "ana@example.com")

	first, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	s.Equal(first.HasPassword, false)
	export, problem := client.New(s.As(first.AccessToken)).GetMyDataExport()
	s.NoProblem(problem)
	s.Equal(export.Actor.Email, new("ana@example.com"))
	s.Equal(export.Actor.AuthMethod, models.GoogleAuthMethod)
	s.Equal(export.Actor.VerifiedAt != nil, true)

	// The next time it's the same account.
	again, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	ana, problem := client.New(s.As(again.AccessToken)).GetIntrospect()
	s.NoProblem(problem)
	s.Equal(ana.Sub.ID, export.Actor.ID)

	register := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem = s.Nobody().PostRegister(register)
	s.IsProblem(problem, errs.ErrEmailTakenForScope)
}

// The same Google account is another person on the platform and in a project.
func (s *OAuthProviders) TestAnAccountInEachPlace() {
	google := s.WithGoogle(s.Config())
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	s.Seed.GoogleLogin(shop)
	onThePlatform := s.Seed.Person("ana")
	inTheShop := s.Seed.User("ana", shop)
	google.As("ana", "ana@example.com")

	tokens, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	ana, problem := client.New(s.As(tokens.AccessToken)).GetIntrospect()
	s.NoProblem(problem)
	s.Equal(ana.Sub.ID, onThePlatform.ID)

	tokens, problem = s.SignInWithGoogle(shop)
	s.NoProblem(problem)
	ana, problem = client.New(s.As(tokens.AccessToken)).GetIntrospect()
	s.NoProblem(problem)
	s.Equal(ana.Sub.ID, inTheShop.ID)
}

// The account keeps the token of the last time.
func (s *OAuthProviders) TestSigningInKeepsTheNewToken() {
	google := s.WithGoogle(s.Config())
	s.Seed.Person("ana")
	google.As("ana", "ana@example.com")
	const token = `SELECT encrypted_access_token FROM actor_external_identities`

	_, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	first := s.DB.One[string](s, token)
	_, problem = s.SignInWithGoogle()
	s.NoProblem(problem)
	s.Equal(s.DB.One[string](s, token) != first, true)
}

// Whoever has an account with that email.

func (s *OAuthProviders) TestAVerifiedAccountIsLinked() {
	google := s.WithGoogle(s.Config())
	ana := s.Seed.Person("ana")
	google.As("ana", "Ana@Example.com")

	tokens, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	s.Equal(tokens.HasPassword, true)
	linked, problem := ana.ListLinkedIdentities()
	s.NoProblem(problem)
	s.Equal(len(linked), 1)
	s.Equal(linked[0].Provider, models.GoogleIdentityProvider)

	// Their password still works.
	login := models.IDXLoginInput{Email: "ana@example.com", Password: identityxtest.Password}
	_, problem = s.Nobody().PostLogin(login)
	s.NoProblem(problem)
}

// Somebody signed up with an email that isn't theirs, and never verified it.
// Google proves who its owner is: the account is theirs, and the other one is out.
func (s *OAuthProviders) TestTheEmailsOwnerTakesTheAccount() {
	google := s.WithGoogle(s.Config())
	boss := s.Seed.Person("boss")
	org := s.Seed.Org("org", boss)
	invitation := models.CreateOrganizationInvitationInput{Email: "ana@example.com", Role: models.InvitationRoleMember}
	_, problem := boss.CreateOrganizationInvitation(org.ID, invitation)
	s.NoProblem(problem)
	register := models.IDXRegisterInput{Email: "ana@example.com", Password: identityxtest.Password}
	problem = s.Nobody().PostRegister(register)
	s.NoProblem(problem)
	login := models.IDXLoginInput{Email: "ana@example.com", Password: identityxtest.Password}
	squatter, problem := s.Nobody().PostLogin(login)
	s.NoProblem(problem)

	google.As("ana", "ana@example.com")
	tokens, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	s.Equal(tokens.HasPassword, false)

	_, problem = s.Nobody().PostLogin(login)
	s.IsProblem(problem, errs.ErrInvalidCredentials)
	_, problem = client.New(s.As(squatter.AccessToken)).GetIntrospect()
	s.IsProblem(problem, errs.ErrTokenRevoked)
	_, problem = s.Nobody().PostRefresh(squatter.RefreshToken)
	s.IsProblem(problem, errs.ErrTokenRevoked)

	// A first password replaces the token that set it.
	password := models.SetPasswordInput{Password: "Owner-Passw0rd!"}
	ana := client.New(s.As(tokens.AccessToken))
	tokens, problem = ana.PostSetPassword(password)
	s.NoProblem(problem)
	_, problem = ana.GetIntrospect()
	s.IsProblem(problem, errs.ErrTokenRevoked)

	// Now that the email is verified, they hear of their invitation.
	told, problem := client.New(s.As(tokens.AccessToken)).ListMyNotifications()
	s.NoProblem(problem)
	s.Equal(len(told.Items), 1)
	s.Equal(told.Items[0].Kind, models.InvitationTargetKindOrganization.NotificationKind())
}

// Google doesn't say whose the email is, so it proves nothing.
func (s *OAuthProviders) TestAnUnverifiedEmailIsRefused() {
	google := s.WithGoogle(s.Config())
	ana := s.Seed.Person("ana")

	google.AsUnverified("stranger", "ana@example.com")
	_, problem := s.SignInWithGoogle()
	s.IsProblem(problem, errs.ErrOAuthEmailUnverified)
	linked, problem := ana.ListLinkedIdentities()
	s.NoProblem(problem)
	s.Equal(len(linked), 0)

	google.AsUnverified("leo", "leo@example.com")
	_, problem = s.SignInWithGoogle()
	s.IsProblem(problem, errs.ErrOAuthEmailUnverified)
	s.Equal(s.DB.Count(s, `actors WHERE email = 'leo@example.com'`), 0)
}

// Signing in brings back an account that was deactivated, for a month.
func (s *OAuthProviders) TestComingBackWithGoogle() {
	google := s.WithGoogle(s.Config())
	s.leave(s.Seed.Person("leo"))
	s.DB.TimePasses(s, 31*day)
	s.leave(s.Seed.Person("ana"))

	google.As("ana", "ana@example.com")
	_, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	s.Equal(s.DB.Count(s, `actors WHERE email = 'ana@example.com' AND deactivated_at IS NULL`), 1)

	google.As("leo", "leo@example.com")
	_, problem = s.SignInWithGoogle()
	s.IsProblem(problem, errs.ErrInvalidCredentials)
	s.Equal(s.DB.Count(s, `actor_external_identities WHERE subject = 'leo'`), 0)
}

// The state of a sign-in.

func (s *OAuthProviders) TestAStateIsForOneSignIn() {
	google := s.WithGoogle(s.Config())
	s.Seed.Person("ana")
	google.As("ana", "ana@example.com")

	state := s.GoToGoogle()
	_, problem := s.BackFromGoogle(state)
	s.NoProblem(problem)
	_, problem = s.BackFromGoogle(state)
	s.IsProblem(problem, errs.ErrOAuthStateNotFound)

	late := s.GoToGoogle()
	s.DB.TimePasses(s, time.Hour)
	_, problem = s.BackFromGoogle(late)
	s.IsProblem(problem, errs.ErrOAuthStateExpired)
}

func (s *OAuthProviders) TestAStateIsForOneProvider() {
	s.WithGitHub(s.Config())
	s.Seed.SuperAdmin("admin")

	_, problem := s.BackFromGoogle(s.GoToGitHub())
	s.IsProblem(problem, errs.ErrOAuthStateMismatch)
}

// GitHub says the email only when it's public. For the others the app asks for
// the list, and takes the main one.
func (s *OAuthProviders) TestAPrivateEmailOnGitHub() {
	github := s.WithGitHub(s.Config())
	s.Seed.SuperAdmin("admin")

	github.Emails(oauth.GitHubEmail{Email: "old@example.com", Verified: true}, oauth.GitHubEmail{Email: "ana@example.com", Primary: true})
	_, problem := s.SignInWithGitHub()
	s.IsProblem(problem, errs.ErrOAuthGitHubEmail)

	github.Emails(oauth.GitHubEmail{Email: "old@example.com", Verified: true}, oauth.GitHubEmail{Email: "ana@example.com", Primary: true, Verified: true})
	tokens, problem := s.SignInWithGitHub()
	s.NoProblem(problem)
	ana, problem := client.New(s.As(tokens.AccessToken)).GetIntrospect()
	s.NoProblem(problem)
	s.Equal(ana.Sub.Email, new("ana@example.com"))
}
