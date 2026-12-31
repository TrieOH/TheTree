package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/models"
	"lib/oauth"

	"golang.org/x/oauth2"
)

// FakeProvider is a local OAuth provider: the token endpoint always
// answers, and userinfo returns whichever account the test set last.
type FakeProvider struct {
	mu       sync.Mutex
	sub      string
	email    string
	verified *bool
	secret   string
	srv      *httptest.Server
}

func (p *FakeProvider) As(sub, email string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sub, p.email, p.verified = sub, email, nil
}

func (p *FakeProvider) AsUnverified(sub, email string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f := new(false)
	p.sub, p.email, p.verified = sub, email, f
}

// Secret is the client's secret in the last sign-in.
func (p *FakeProvider) Secret() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.secret
}

func NewFakeProvider(t *testing.T) *FakeProvider {
	t.Helper()
	p := &FakeProvider{}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		_, p.secret, _ = r.BasicAuth()
		p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": "fake-access", "token_type": "bearer", "expires_in": "3600",
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		body := map[string]any{"id": p.sub, "email": p.email}
		if p.verified != nil {
			body["verified_email"] = *p.verified
		}
		_ = json.NewEncoder(w).Encode(body)
	})
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

func (p *FakeProvider) Meta() map[string]oauth.Provider {
	prov := oauth.Provider{
		Endpoint:    oauth2.Endpoint{TokenURL: p.srv.URL + "/token", AuthURL: p.srv.URL + "/auth"},
		Scopes:      []string{"email"},
		Userinfo:    p.srv.URL + "/userinfo",
		RedirectURL: "http://localhost/callback",
	}
	return map[string]oauth.Provider{"google": prov, "github": prov}
}

func Must(t *testing.T, label string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", label, err)
	}
}

func (f *API) Do(t *testing.T, method, path, bearer, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader([]byte(body)))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	f.Handler.ServeHTTP(rec, req)
	return rec
}

func ScopeQuery(projectID *uuid.UUID) string {
	if projectID == nil {
		return ""
	}
	return "?project_id=" + projectID.String()
}

func DecodeTokens(t *testing.T, rec *httptest.ResponseRecorder, want int) models.UserTokensOutput {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("want %d, got %d: %s", want, rec.Code, rec.Body.String())
	}
	var out models.UserTokensOutput
	Must(t, "decode tokens", json.Unmarshal(rec.Body.Bytes(), &out))
	if out.AccessToken == "" {
		t.Fatalf("no access token in %s", rec.Body.String())
	}
	return out
}

func WantProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, slug string) {
	t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String(), slug) {
		t.Fatalf("want %d %s, got %d: %s", status, slug, rec.Code, rec.Body.String())
	}
}

func (f *API) Register(t *testing.T, email, password string, projectID *uuid.UUID) {
	t.Helper()
	body := `{"email":"` + email + `","password":"` + password + `"}`
	rec := f.Do(t, http.MethodPost, "/auth/register"+ScopeQuery(projectID), "", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s: %d %s", email, rec.Code, rec.Body.String())
	}
}

func (f *API) Login(t *testing.T, email, password string, projectID *uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"email":"` + email + `","password":"` + password + `"}`
	return f.Do(t, http.MethodPost, "/auth/login"+ScopeQuery(projectID), "", body)
}

func (f *API) ActorByEmail(t *testing.T, email string, projectID *uuid.UUID) *models.Actor {
	t.Helper()
	a, err := f.DB.GetActorByEmail(context.Background(), db.GetActorByEmailParams{Email: email, ProjectID: projectID})
	Must(t, "actor by email "+email, err)
	return a
}

func stateFromURL(t *testing.T, raw string) string {
	t.Helper()
	var body struct {
		URL string `json:"url"`
	}
	Must(t, "decode connect", json.Unmarshal([]byte(raw), &body))
	u, err := url.Parse(body.URL)
	Must(t, "parse connect url", err)
	state := u.Query().Get("state")
	if state == "" {
		t.Fatalf("no state in %s", body.URL)
	}
	return state
}

// SignInState starts a sign-in and returns its state.
func (f *API) SignInState(t *testing.T, provider string, projectID *uuid.UUID) string {
	t.Helper()
	rec := f.Do(t, http.MethodGet, "/auth/"+provider+"/connect"+ScopeQuery(projectID), "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body.String())
	}
	return stateFromURL(t, rec.Body.String())
}

// OauthSignIn runs a google connect and callback for the provider account
// the fake provider currently serves.
func (f *API) OauthSignIn(t *testing.T, projectID *uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	state := f.SignInState(t, "google", projectID)
	return f.Do(t, http.MethodGet, "/auth/google/callback?code=c&state="+state, "", "")
}

// LinkState starts a google link flow for the bearer and returns its state.
func (f *API) LinkState(t *testing.T, bearer string) string {
	t.Helper()
	rec := f.Do(t, http.MethodGet, "/auth/identities/google/connect", bearer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("link connect: %d %s", rec.Code, rec.Body.String())
	}
	return stateFromURL(t, rec.Body.String())
}

func (f *API) LinkCallback(t *testing.T, provider, bearer, state string) *httptest.ResponseRecorder {
	t.Helper()
	return f.Do(t, http.MethodPost, "/auth/identities/"+provider+"/callback", bearer, `{"code":"c","state":"`+state+`"}`)
}

func (f *API) Introspect(t *testing.T, bearer string) models.Identity {
	t.Helper()
	rec := f.Do(t, http.MethodGet, "/auth/introspect", bearer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("introspect: %d %s", rec.Code, rec.Body.String())
	}
	var ident models.Identity
	Must(t, "decode identity", json.Unmarshal(rec.Body.Bytes(), &ident))
	return ident
}

func (f *API) CountHumans(t *testing.T, email string, projectID *uuid.UUID) int {
	t.Helper()
	var n int
	err := f.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM actors WHERE type = 'human' AND LOWER(email) = LOWER($1) AND project_id IS NOT DISTINCT FROM $2`,
		email, projectID).Scan(&n)
	Must(t, "count humans", err)
	return n
}
