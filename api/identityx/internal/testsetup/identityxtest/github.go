package identityxtest

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"

	"IdentityX/internal/app"
	"IdentityX/models"
	"lib/oauth"

	"github.com/TrieOH/ts/kit/testclient"
)

// GitHub answers for GitHub in one test, like Google does. Whoever signs in
// keeps their email private, so the app has to ask for their list.
type GitHub struct {
	server *httptest.Server
	emails atomic.Pointer[[]oauth.GitHubEmail]
}

// WithGitHub is WithGoogle, for GitHub.
func (s *Suite) WithGitHub(cfg app.Config) *GitHub {
	s.Helper()
	g := &GitHub{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]string{"access_token": "github-access", "token_type": "bearer"})
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"id": 583231, "email": nil})
	})
	mux.HandleFunc("GET /user/emails", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, g.emails.Load())
	})
	g.server = httptest.NewServer(mux)
	s.Cleanup(g.server.Close)
	cfg.GithubClientID, cfg.GithubClientSecret = "platform", "platform-secret"
	cfg.OAuthAddresses = map[string]oauth.Addresses{"github": {
		Auth:     g.server.URL + "/auth",
		Token:    g.server.URL + "/token",
		Userinfo: g.server.URL + "/user",
		Emails:   g.server.URL + "/user/emails",
	}}
	s.DeployApp(s.App(cfg))
	return g
}

// Emails are the ones of who signs in with GitHub from now on.
func (g *GitHub) Emails(emails ...oauth.GitHubEmail) { g.emails.Store(&emails) }

// SignInWithGitHub signs in to the platform.
func (s *Suite) SignInWithGitHub() (models.UserTokensOutput, *testclient.Problem) {
	s.Helper()
	return s.backFrom("github", s.GoToGitHub())
}

// GoToGitHub starts a sign-in to the platform, and returns its state.
func (s *Suite) GoToGitHub() string {
	s.Helper()
	return s.goTo("github", nil)
}
