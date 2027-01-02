package identityxtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"IdentityX/gen/client"
	"IdentityX/internal/app"
	"IdentityX/models"
	"lib/oauth"

	"github.com/TrieOH/ts/kit/testclient"
)

// Google answers for Google in one test, which starts the app with its
// Addresses.
type Google struct {
	server  *httptest.Server
	account atomic.Pointer[googleAccount]
	secret  atomic.Value
}

// googleAccount is how Google describes who signed in.
type googleAccount struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
}

// StartGoogle stops it when the test ends.
func StartGoogle(tb testing.TB) *Google {
	tb.Helper()
	g := &Google{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		g.secret.Store(r.FormValue("client_secret"))
		answer(w, map[string]any{"access_token": "google-access", "token_type": "Bearer", "expires_in": 3600})
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, g.account.Load())
	})
	g.server = httptest.NewServer(mux)
	tb.Cleanup(g.server.Close)
	return g
}

// As is who signs in with Google from now on.
func (g *Google) As(id, email string) {
	g.account.Store(&googleAccount{ID: id, Email: email, VerifiedEmail: true})
}

// AsUnverified is As, when Google doesn't know whether the email is theirs.
func (g *Google) AsUnverified(id, email string) {
	g.account.Store(&googleAccount{ID: id, Email: email})
}

// Secret is the client's, in the last sign-in.
func (g *Google) Secret() string {
	secret, _ := g.secret.Load().(string)
	return secret
}

// Addresses are for Config.OAuthAddresses.
func (g *Google) Addresses() map[string]oauth.Addresses {
	return map[string]oauth.Addresses{"google": {
		Auth:     g.server.URL + "/auth",
		Token:    g.server.URL + "/token",
		Userinfo: g.server.URL + "/userinfo",
	}}
}

// WithGoogle starts the app again with some settings, over a Google of the
// test's. It comes first: whoever is signed in still asks the app from before.
func (s *Suite) WithGoogle(cfg app.Config) *Google {
	s.Helper()
	google := StartGoogle(s.T)
	cfg.OAuthAddresses = google.Addresses()
	cfg.GoogleClientID, cfg.GoogleClientSecret = "platform", "platform-secret"
	s.DeployApp(s.App(cfg))
	return google
}

// SignInWithGoogle signs in as whoever Google says, to the platform or to a
// project.
func (s *Suite) SignInWithGoogle(project ...models.Project) (models.UserTokensOutput, *testclient.Problem) {
	s.Helper()
	return s.BackFromGoogle(s.GoToGoogle(project...))
}

// GoToGoogle starts a sign-in, and returns its state.
func (s *Suite) GoToGoogle(project ...models.Project) string {
	s.Helper()
	return s.goTo("google", project)
}

// BackFromGoogle finishes the sign-in of a state.
func (s *Suite) BackFromGoogle(state string) (models.UserTokensOutput, *testclient.Problem) {
	s.Helper()
	return s.backFrom("google", state)
}

// GoLinkGoogle starts linking their Google account, and returns its state.
func (p *Person) GoLinkGoogle() string {
	p.suite.Helper()
	connect, problem := p.GetIdentityLinkConnect("google")
	p.suite.NoProblem(problem)
	page, err := url.Parse(connect.URL)
	if err != nil {
		p.suite.Fatal(err)
	}
	return page.Query().Get("state")
}

// LinkGoogle links their Google account, which is whoever Google says.
func (p *Person) LinkGoogle() *testclient.Problem {
	p.suite.Helper()
	back := client.LinkIdentityRequest{Code: "code", State: p.GoLinkGoogle()}
	_, problem := p.PostIdentityLinkCallback("google", back)
	return problem
}

func (s *Suite) goTo(provider string, project []models.Project) string {
	s.Helper()
	path := "/auth/" + provider + "/connect"
	if len(project) > 0 {
		path += "?project_id=" + project[0].ID.String()
	}
	connect, problem := s.Call(http.MethodGet, path, nil).Model[struct{ URL string }]()
	s.NoProblem(problem)
	page, err := url.Parse(connect.URL)
	if err != nil {
		s.Fatal(err)
	}
	return page.Query().Get("state")
}

func (s *Suite) backFrom(provider, state string) (models.UserTokensOutput, *testclient.Problem) {
	s.Helper()
	path := "/auth/" + provider + "/callback?code=code&state=" + state
	return s.Call(http.MethodGet, path, nil).Model[models.UserTokensOutput]()
}

func answer(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}
