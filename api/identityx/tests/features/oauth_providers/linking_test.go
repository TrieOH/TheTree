package oauth_providers_test

import (
	"net/url"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/testclient"
)

// Linking by hand, from the settings of whoever is signed in.

// goLink starts linking who's Google account, and returns its state.
func (s *OAuthProviders) goLink(who *identityxtest.Person) string {
	s.Helper()
	connect, problem := who.GetIdentityLinkConnect("google")
	s.NoProblem(problem)
	page, err := url.Parse(connect.URL)
	if err != nil {
		s.Fatal(err)
	}
	return page.Query().Get("state")
}

// link links who's Google account.
func (s *OAuthProviders) link(who *identityxtest.Person) *testclient.Problem {
	s.Helper()
	back := client.LinkIdentityRequest{Code: "code", State: s.goLink(who)}
	_, problem := who.PostIdentityLinkCallback("google", back)
	return problem
}

func (s *OAuthProviders) TestLinkingAnotherEmail() {
	google := s.WithGoogle(s.Config())
	ana := s.Seed.Person("ana")
	linked, problem := ana.ListLinkedIdentities()
	s.NoProblem(problem)
	s.Equal(len(linked), 0)

	google.As("ana", "ana.personal@example.com")
	problem = s.link(ana)
	s.NoProblem(problem)
	// Once more changes nothing.
	problem = s.link(ana)
	s.NoProblem(problem)
	linked, problem = ana.ListLinkedIdentities()
	s.NoProblem(problem)
	s.Equal(len(linked), 1)
	s.Equal(linked[0].Provider, models.GoogleIdentityProvider)

	tokens, problem := s.SignInWithGoogle()
	s.NoProblem(problem)
	who, problem := client.New(s.As(tokens.AccessToken)).GetIntrospect()
	s.NoProblem(problem)
	s.Equal(who.Sub.ID, ana.ID)
}

// Somebody sent to the end of another's linking would get their Google account.
func (s *OAuthProviders) TestALinkIsForWhoStartedIt() {
	google := s.WithGoogle(s.Config())
	ana, leo := s.Seed.Person("ana"), s.Seed.Person("leo")
	google.As("ana", "ana@example.com")

	back := client.LinkIdentityRequest{Code: "code", State: s.goLink(ana)}
	_, problem := leo.PostIdentityLinkCallback("google", back)
	s.IsProblem(problem, errs.ErrOAuthStateMismatch)
	back.State = s.goLink(ana)
	_, problem = ana.PostIdentityLinkCallback("github", back)
	s.IsProblem(problem, errs.ErrOAuthStateMismatch)

	// Signing in and linking don't take each other's.
	back.State = s.GoToGoogle()
	_, problem = ana.PostIdentityLinkCallback("google", back)
	s.IsProblem(problem, errs.ErrOAuthStateMismatch)
	_, problem = s.BackFromGoogle(s.goLink(ana))
	s.IsProblem(problem, errs.ErrOAuthStateMismatch)
}

func (s *OAuthProviders) TestAGoogleAccountForEachPerson() {
	google := s.WithGoogle(s.Config())
	ana, leo := s.Seed.Person("ana"), s.Seed.Person("leo")
	google.As("ana", "ana@example.com")
	problem := s.link(ana)
	s.NoProblem(problem)

	problem = s.link(leo)
	s.IsProblem(problem, errs.ErrIdentityLinkedToAnotherAccount)
	google.As("ana-at-work", "ana.work@example.com")
	problem = s.link(ana)
	s.IsProblem(problem, errs.ErrProviderAlreadyLinked)
}

func (s *OAuthProviders) TestUnlinking() {
	google := s.WithGoogle(s.Config())
	ana := s.Seed.Person("ana")
	google.As("ana", "ana@example.com")
	problem := s.link(ana)
	s.NoProblem(problem)

	problem = ana.UnlinkIdentity("google")
	s.NoProblem(problem)
	linked, problem := ana.ListLinkedIdentities()
	s.NoProblem(problem)
	s.Equal(len(linked), 0)
	problem = ana.UnlinkIdentity("google")
	s.IsProblem(problem, errs.ErrExternalIdentityNotFound)
}
