package oauth_providers_test

import (
	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
)

// Who signed up with Google has to set a password before anything else. Until
// then they can only see who they are, refresh or end their sessions, and leave.

func (s *OAuthProviders) TestWithoutAPassword() {
	google := s.WithGoogle(s.Config())
	s.Seed.SuperAdmin("admin")
	google.As("ana", "ana@example.com")
	tokens, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	ana := client.New(s.As(tokens.AccessToken))

	_, problem = ana.ListMyNotifications()
	s.IsProblem(problem, errs.ErrPasswordSetupRequired)
	_, problem = ana.ListLinkedIdentities()
	s.IsProblem(problem, errs.ErrPasswordSetupRequired)
	// Google is their only way in.
	problem = ana.UnlinkIdentity("google")
	s.IsProblem(problem, errs.ErrPasswordSetupRequired)
	change := models.ChangePasswordInput{CurrentPassword: "none", NewPassword: identityxtest.Password}
	problem = ana.PostChangePassword(change)
	s.IsProblem(problem, errs.ErrPasswordSetupRequired)

	who, problem := ana.GetIntrospect()
	s.NoProblem(problem)
	s.Equal(who.HasPassword, false)
	refreshed, problem := s.Nobody().PostRefresh(tokens.RefreshToken)
	s.NoProblem(problem)
	s.Equal(refreshed.HasPassword, false)
	problem = client.New(s.As(refreshed.AccessToken)).PostLogout()
	s.NoProblem(problem)
	again, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	problem = client.New(s.As(again.AccessToken)).PostLogoutAll()
	s.NoProblem(problem)
}

// Setting one asks for the legal documents, and nobody accepts those to leave.
func (s *OAuthProviders) TestLeavingWithoutAPassword() {
	google := s.WithGoogle(s.Config())
	s.Seed.SuperAdmin("admin")
	google.As("ana", "ana@example.com")
	tokens, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	ana := client.New(s.As(tokens.AccessToken))

	export, problem := ana.GetMyDataExport()
	s.NoProblem(problem)
	s.Equal(export.Actor.Email, new("ana@example.com"))
	problem = ana.PostDeactivate(client.DeactivateAccountRequest{})
	s.NoProblem(problem)
}

// Setting it on one device is enough for the others.
func (s *OAuthProviders) TestAPasswordSetOnAnotherDevice() {
	google := s.WithGoogle(s.Config())
	s.Seed.SuperAdmin("admin")
	google.As("ana", "ana@example.com")
	onThePhone, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	onTheLaptop, problem := s.SignInWithGoogle()
	s.NoProblem(problem)

	password := models.SetPasswordInput{Password: identityxtest.Password}
	_, problem = client.New(s.As(onThePhone.AccessToken)).PostSetPassword(password)
	s.NoProblem(problem)

	ana := client.New(s.As(onTheLaptop.AccessToken))
	_, problem = ana.ListMyNotifications()
	s.NoProblem(problem)
	who, problem := ana.GetIntrospect()
	s.NoProblem(problem)
	s.Equal(who.HasPassword, true)
}
