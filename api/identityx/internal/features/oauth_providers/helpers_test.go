package oauth_providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/features/tos"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"lib/oauth"

	"golang.org/x/oauth2"
	"resty.dev/v3"
)

// platformGoogle configures IdentityX's own google login.
var platformGoogle = map[string]oauth.Credentials{
	"google": {ClientID: "platform-id", ClientSecret: "platform-secret"},
}

// providerEmail and providerSubject are the account the test provider signs
// in.
const (
	providerEmail   = "user@example.com"
	providerSubject = "subject-1"
)

// testProviderMeta points the google provider metadata at a local server
// serving the token exchange and userinfo calls, so tests never touch the
// network and never mutate the package-level registry: the map is injected
// into the operations constructor alongside a plain resty client.
func testProviderMeta(t *testing.T) map[string]oauth.Provider {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.FormValue("grant_type") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": "test-access-token",
			"token_type":   "bearer",
			"expires_in":   "3600",
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-access-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"id": providerSubject, "email": providerEmail,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return map[string]oauth.Provider{
		"google": {
			Endpoint:    oauth2.Endpoint{TokenURL: srv.URL + "/token", AuthURL: srv.URL + "/auth"},
			Scopes:      []string{"email"},
			Userinfo:    srv.URL + "/userinfo",
			RedirectURL: "http://localhost/callback",
		},
	}
}

// fixture is the operations as in production, with a provider that is a
// local server, over a database with a project in it.
type fixture struct {
	*testseed.World

	t       *testing.T
	ops     *Operations
	project *models.Project
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	w := testseed.New(t)
	project := w.AProject("acme")
	w.SigningKey(nil)
	w.SigningKey(&project.ID)
	return &fixture{World: w, t: t, project: project, ops: New(Deps{
		DB: w.DB, Authz: w.Authz, Tx: w.Tx, Vault: testseed.Vault, PlatformCreds: platformGoogle,
		Tokens: tokens.NewManager(w.DB, tokens.Config{AccessTTL: time.Hour, RefreshTTL: 24 * time.Hour, Vault: testseed.Vault}, tokens.WithTx(w.Tx)),
		Tos:    tos.New(tos.Deps{DB: w.DB, Authz: w.Authz}),
		Client: resty.New(), Meta: testProviderMeta(t),
	})}
}

// provider configures the project's own google login.
func (f *fixture) provider(enabled bool) *models.ProjectOAuthProviders {
	f.t.Helper()
	secret, err := testseed.Vault.EncryptPrivateKey([]byte("proj-secret"))
	if err != nil {
		f.t.Fatalf("encrypt: %v", err)
	}
	ctx := context.Background()
	row, err := f.DB.CreateProjectOAuthProvider(ctx, sqlc.CreateProjectOAuthProviderParams{
		ProjectID: f.project.ID, Provider: models.GoogleIdentityProvider, ClientID: "proj-client-id",
		EncryptedClientSecret: secret, CallbackUrl: "https://app.example.com/callback",
	})
	if err == nil {
		row, err = f.DB.SetProjectOAuthProviderEnabled(ctx, sqlc.SetProjectOAuthProviderEnabledParams{ID: row.ID, Enabled: enabled})
	}
	if err != nil {
		f.t.Fatalf("seed provider: %v", err)
	}
	return row
}

// terms makes version the project's current terms.
func (f *fixture) terms(version int) {
	f.t.Helper()
	_, err := f.DB.InsertTos(context.Background(), sqlc.InsertTosParams{
		ProjectID: &f.project.ID, Version: version, Content: "terms", EffectiveAt: time.Now(),
	})
	if err != nil {
		f.t.Fatalf("seed terms: %v", err)
	}
}

// identity links the provider's account to actor.
func (f *fixture) identity(actor *models.Actor) *models.ActorExternalIdentities {
	f.t.Helper()
	identity, err := f.DB.CreateExternalIdentity(context.Background(), sqlc.CreateExternalIdentityParams{
		ActorID: actor.ID, Provider: models.GoogleIdentityProvider, Subject: providerSubject,
		Email: actor.Email, EncryptedAccessToken: new("old-token"),
	})
	if err != nil {
		f.t.Fatalf("seed identity: %v", err)
	}
	return identity
}

// state is the login state of a flow under way. Each edit changes what is
// stored.
func (f *fixture) state(projectID *uuid.UUID, edits ...func(*sqlc.CreateOAuthLoginStateParams)) {
	f.t.Helper()
	in := sqlc.CreateOAuthLoginStateParams{
		State: "state-token", Provider: models.GoogleIdentityProvider, ProjectID: projectID, ExpiresAt: time.Now().Add(time.Hour),
	}
	for _, edit := range edits {
		edit(&in)
	}
	_, err := f.DB.CreateOAuthLoginState(context.Background(), in)
	if err != nil {
		f.t.Fatalf("seed state: %v", err)
	}
}

// theState is the one login state there is.
func (f *fixture) theState() *models.OAuthLoginState {
	f.t.Helper()
	token := testseed.Read[string](f.World, `SELECT state FROM oauth_login_states`)
	state, err := f.DB.GetOAuthLoginState(context.Background(), token)
	if err != nil {
		f.t.Fatalf("read state: %v", err)
	}
	return state
}

func (f *fixture) callback() (*models.UserTokensOutput, error) {
	return f.ops.GetOAuthCallback(context.Background(), "google", "code", "state-token")
}

// signsIn finishes the flow under way, and gives the account the provider's
// is linked to in a scope.
func (f *fixture) signsIn(projectID *uuid.UUID) *models.Actor {
	f.t.Helper()
	out, err := f.callback()
	if err != nil {
		f.t.Fatalf("Callback: %v", err)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		f.t.Fatal("want a token pair")
	}
	identity, err := f.DB.GetExternalIdentityByProviderAndSubject(context.Background(), sqlc.GetExternalIdentityByProviderAndSubjectParams{
		Provider: models.GoogleIdentityProvider, Subject: providerSubject, ProjectID: projectID,
	})
	if err != nil {
		f.t.Fatalf("the provider's account isn't linked: %v", err)
	}
	return f.Reload(&models.Actor{ID: identity.ActorID})
}

// count is how many rows a table has.
func (f *fixture) count(table string) int {
	f.t.Helper()
	return testseed.Read[int](f.World, `SELECT count(*) FROM `+table)
}

// as signs in as a new member of the project with a role.
func (f *fixture) as(role models.ProjectRole) context.Context {
	f.t.Helper()
	member := f.Actor("member@trieoh.com")
	f.ProjectMember(f.project, member, role)
	return testseed.As(member)
}
