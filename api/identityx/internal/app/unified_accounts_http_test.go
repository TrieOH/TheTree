package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	spec "IdentityX"
	"IdentityX/errs"
	"IdentityX/internal/app/errmap"
	"IdentityX/internal/authz"
	"IdentityX/internal/clientinfo"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/moderation"
	"IdentityX/internal/features/notifications"
	"IdentityX/internal/features/oauth_providers"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/reports"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/keys"
	"IdentityX/internal/openapi"
	"IdentityX/internal/problems"
	"IdentityX/internal/sessiongate"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"lib/oauth"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/TrieOH/ts/kit/validator"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ovechkin-dm/mockio/v2/mock"
	"golang.org/x/oauth2"
	"resty.dev/v3"
)

// fakeProvider is a local OAuth provider: the token endpoint always
// answers, and userinfo returns whichever account the test set last.
type fakeProvider struct {
	mu       sync.Mutex
	sub      string
	email    string
	verified *bool
	srv      *httptest.Server
}

func (p *fakeProvider) as(sub, email string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sub, p.email, p.verified = sub, email, nil
}

func (p *fakeProvider) asUnverified(sub, email string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f := false
	p.sub, p.email, p.verified = sub, email, &f
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	p := &fakeProvider{}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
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

func (p *fakeProvider) meta() map[string]oauth.Provider {
	prov := oauth.Provider{
		Endpoint:    oauth2.Endpoint{TokenURL: p.srv.URL + "/token", AuthURL: p.srv.URL + "/auth"},
		Scopes:      []string{"email"},
		Userinfo:    p.srv.URL + "/userinfo",
		RedirectURL: "http://localhost/callback",
	}
	return map[string]oauth.Provider{"google": prov, "github": prov}
}

// backfillRecorder records the invitation backfills the OAuth flow asks
// for (the backfill itself is the invitations feature's, tested there).
type backfillRecorder struct {
	mu    sync.Mutex
	calls []uuid.UUID
}

func (b *backfillRecorder) BackfillNotificationsForActor(_ context.Context, actorID uuid.UUID, _ string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls = append(b.calls, actorID)
	return nil
}

func (b *backfillRecorder) count(id uuid.UUID) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := 0
	for _, c := range b.calls {
		if c == id {
			n++
		}
	}
	return n
}

type unifiedFixture struct {
	pool       *pgxpool.Pool
	r          *testrepos.Repos
	router     chi.Router
	provider   *fakeProvider
	authnOps   *authn.Operations
	oauthOps   *oauth_providers.Operations
	legalOps   *legal_documents.Operations
	projectOps *projects.Operations
	backfills  *backfillRecorder
	project    *models.Project
	jobs       *jobRecorder

	verifications *verification.Operations
	// now moves the clock of verification.
	now func() time.Time
}

// jobRecorder keeps the jobs of the features that queue through it.
type jobRecorder struct {
	mu   sync.Mutex
	jobs []libjobs.Job
}

func (r *jobRecorder) Enqueue(_ context.Context, job libjobs.Job) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs = append(r.jobs, job)
	return nil
}

// newUnifiedFixture wires the real auth stack against a real database: JWT
// verification, the spec chains, the password-setup gate, and the authn,
// oauth_providers and actors operations, with OAuth pointed at a local
// provider for the platform and for one project.
func newUnifiedFixture(t *testing.T) *unifiedFixture {
	t.Helper()
	ctx := context.Background()
	validator.SetupValidator()
	database.UseConstraints(problems.Constraints())
	pool := testdb.Postgres(t, "../../db/migrations")
	tx := database.NewPGXTxRunner(pool)
	q := sqlc.New(pool)
	r := testrepos.New(q)
	ctrl := mock.NewMockController(t)

	keysMgr := keys.NewManager(r.CryptoKeys, r.Projects, keys.Config{
		KeyLifetime: 168 * time.Hour, RefreshTTL: 7 * 24 * time.Hour, RotateInterval: time.Hour, Vault: testVault,
	}, keys.WithTx(tx))
	authzSvc := authz.New(r.Organizations, r.Projects, r.PlatformRoles)
	enq := mock.Mock[emails.Enqueuer](ctrl)
	actionTokens := tokens.NewActionTokenManager(r.ActionTokens, []byte("test-hmac-secret-32-bytes-long!!"), tokens.ActionTokenConfig{
		VerifyTTL: time.Hour, ResetTTL: time.Hour,
	})
	provider := newFakeProvider(t)
	backfills := &backfillRecorder{}
	f := &unifiedFixture{pool: pool, r: r, provider: provider, backfills: backfills, jobs: &jobRecorder{}, now: time.Now}
	f.verifications = verification.New(verification.Deps{
		Verifications: verification.NewRepo(q), Contacts: r.Projects, Projects: r.Projects, Notifier: r.Moderation, ActionTokens: actionTokens,
		Authz: authzSvc, Audit: r.Audit(), Jobs: f.jobs, Tx: tx, AppName: "IdentityX", AppURL: "https://idx.test",
		Now: func() time.Time { return f.now() },
	})
	legalOps := legal_documents.New(legal_documents.Deps{
		Verification: f.verifications,
		Legal:        r.Legal, Projects: r.Projects, Actors: r.Actors, PlatformRoles: r.PlatformRoles, Authz: authzSvc,
		Drafts: r.Legal, Notices: r.Legal, Hasher: testrepos.Hasher(), Audit: r.Audit(), Jobs: enq, Tx: tx,
	})
	gate := sessiongate.New(sessiongate.Deps{
		Projects: legalOps, Limit: f.verifications, Bans: r.Moderation, Hasher: testrepos.Hasher(), Tokens: actionTokens, ContactEmail: "contact@idx.test",
	})
	tokensMgr := tokens.NewManager(r.CryptoKeys, r.Blacklist, r.Actors, r.Projects, tokens.Config{
		Issuer: "https://identityx.test", AccessTTL: time.Hour, RefreshTTL: 7 * 24 * time.Hour, Vault: testVault,
	}, tokens.WithTx(tx), tokens.WithKeys(keysMgr), tokens.WithLegalDeadlines(legalOps), tokens.WithSessionGate(gate))
	f.legalOps = legalOps
	f.authnOps = authn.New(authn.Deps{
		Actors: r.Actors, Projects: r.Projects, Orgs: r.Organizations, PlatformRoles: r.PlatformRoles,
		EmailChanges: r.EmailChanges, Tokens: tokensMgr, ActionTokens: actionTokens,
		EmailSender: emails.NewSender(actionTokens, "https://idx.test", "IdentityX", enq),
		Legal:       legalOps, Gate: gate, Audit: r.Audit(), Tx: tx,
	})
	f.oauthOps = oauth_providers.New(oauth_providers.Deps{
		Providers: r.OAuthProviders, LoginStates: r.OAuthProviders, Projects: r.Projects,
		External: r.ExternalIdentities, Actors: r.Actors, Authz: authzSvc, Tokens: tokensMgr, Legal: legalOps, Gate: gate,
		Invitations: backfills, Audit: r.Audit(), Client: resty.New(), Meta: provider.meta(), Tx: tx, Vault: testVault,
		PlatformCreds: map[string]oauth.Credentials{
			"google": {ClientID: "plat-google", ClientSecret: "s"},
			"github": {ClientID: "plat-github", ClientSecret: "s"},
		},
	})
	actorsOps := actors.New(actors.Deps{Actors: r.Actors, Export: r.Actors, AuditLog: r.AuditLog, Profiles: r.Profiles, Projects: r.Projects, Authz: authzSvc, Audit: r.Audit(), Gate: gate, Tx: tx})
	apiKeysOps := api_keys.New(api_keys.Deps{HmacSecret: []byte("k"), Actors: r.Actors, APIKeys: r.APIKeys, Projects: r.Projects, Authz: authzSvc, Audit: r.Audit(), Tx: tx})

	f.project = f.seedProject(t)
	mustNoErrApp(t, "EnsureAll", keysMgr.EnsureAll(ctx))

	specOps, err := openapispec.Operations(spec.OpenAPISpec)
	mustNoErrApp(t, "parse spec", err)
	httpserver.UseProblems(problems.Mapper(errmap.Problem), "http://identityx.test")
	httpserver.UseOperationProblems(specOps, false)
	chains, err := httpserver.Chains(specOps, authPrimitives(authenticators(tokensMgr, apiKeysOps), authzSvc))
	mustNoErrApp(t, "chains", err)
	mustNoErrApp(t, "password gate", gatePasswordSetup(chains, actorHasPassword(r.Actors)))
	mustNoErrApp(t, "legal gate", gateLegalAcceptance(chains, legalOps.CheckAccess))
	mustNoErrApp(t, "optional auth", attachOptionalAuth(chains, authenticators(tokensMgr, apiKeysOps)))
	mustNoErrApp(t, "data access", acceptDataAccess(chains, dataAccessOpener(actionTokens, tokensMgr, r.Actors)))
	transferOps := r.TransferOps(tx, r.Audit(), legalOps)
	transferOps.Verification = f.verifications
	f.projectOps = projects.New(projects.Deps{
		Keys: keysMgr, Projects: r.Projects, Orgs: r.Organizations, Actors: r.Actors, Authz: authzSvc, Audit: r.Audit(), Tx: tx,
		Legal: legalOps, Transfers: transferOps, Directory: r.Projects, Vault: testVault, Domains: r.Projects, Verification: f.verifications,
	})
	orgOps := organizations.New(organizations.Deps{
		Actors: r.Actors, Orgs: r.Organizations, Profiles: r.Profiles, Schemas: r.ProfileSchemas, Authz: authzSvc, Audit: r.Audit(),
		Transfers: transferOps, Tx: tx,
	})
	profileOps := profiles.New(profiles.Deps{Profiles: r.Profiles, Schemas: r.ProfileSchemas, Actors: r.Actors, Authz: authzSvc, Audit: r.Audit()})
	// The kit's own stack, which names the client, as production runs it.
	router, _ := httpserver.NewRouter(httpserver.Config{
		AppName: "identityx", ClientIPHeader: "none", RateLimit: httpserver.RateLimit{Disabled: true}, KeyProject: apiKeysOps.KeyProject,
	})
	invitationOps := invitations.New(invitations.Deps{
		Invitations: r.Invitations, Notifications: r.Notifications, Orgs: r.Organizations, Projects: r.Projects, Actors: r.Actors,
		Profiles: r.Profiles, Authz: authzSvc, Audit: r.Audit(), Jobs: f.jobs, Tx: tx,
	})
	moderationOps := moderation.New(moderation.Deps{
		Moderation: r.Moderation, Identities: r.Moderation, Actors: r.Actors, EmailChanges: r.EmailChanges, Projects: r.Projects,
		PlatformRoles: r.PlatformRoles, Authz: authzSvc, Hasher: testrepos.Hasher(), Transfers: transferOps, Invitations: invitationOps,
		Audit: r.Audit(), Jobs: f.jobs, Tx: tx, AppName: "IdentityX", ContactEmail: "contact@idx.test",
	})
	reportOps := reports.New(reports.Deps{Reports: reports.NewRepo(q), Authz: authzSvc, Audit: r.Audit(), Tx: tx})
	auditOps := audit_log.New(audit_log.Deps{Entries: r.AuditLog, Authz: authzSvc})
	openapi.Mount(router.With(clientinfo.Middleware), serverFrom(operations{authn: f.authnOps, oauthProviders: f.oauthOps, actors: actorsOps, auditLog: auditOps, apiKeys: apiKeysOps, legalDocuments: legalOps, projects: f.projectOps, organizations: orgOps, profiles: profileOps, transfers: transferOps, notifications: notifications.New(notifications.Deps{Notifications: r.Notifications}), moderation: moderationOps, reports: reportOps, invitations: invitationOps, verification: f.verifications}), chains)
	f.router = router
	return f
}

func mustNoErrApp(t *testing.T, label string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", label, err)
	}
}

// seedProject creates an organization, a project and its google provider.
func (f *unifiedFixture) seedProject(t *testing.T) *models.Project {
	t.Helper()
	ctx := context.Background()
	ownerEmail := "owner-" + uuid.New().String()[:8] + "@trieoh.com"
	owner, err := f.r.Actors.Register(ctx, models.Actor{AuthMethod: models.PasswordAuthMethod, Email: &ownerEmail, Type: models.HumanActorType})
	mustNoErrApp(t, "owner", err)
	org, err := f.r.Organizations.Create(ctx, models.Organization{OwnerID: owner.ID, Name: "Org", Slug: "org-" + uuid.New().String()[:8]})
	mustNoErrApp(t, "org", err)
	proj, err := f.r.Projects.Create(ctx, models.Project{
		OrganizationID: &org.ID, OwnerID: owner.ID, Name: "App", BrandSlug: "app" + strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' {
				return r
			}
			return 'x'
		}, uuid.New().String()[:8]), Metadata: json.RawMessage(`{}`),
	})
	mustNoErrApp(t, "project", err)
	secret, err := testVault.EncryptPrivateKey([]byte("proj-secret"))
	mustNoErrApp(t, "seal", err)
	_, err = f.r.OAuthProviders.Create(ctx, models.ProjectOAuthProviders{
		ProjectID: proj.ID, Provider: models.GoogleIdentityProvider, ClientID: "proj-google",
		EncryptedClientSecret: secret, CallbackURL: "https://app.test/callback", Enabled: true,
	})
	mustNoErrApp(t, "provider", err)
	return proj
}

func (f *unifiedFixture) do(t *testing.T, method, path, bearer, body string, headers ...string) *httptest.ResponseRecorder {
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
	f.router.ServeHTTP(rec, req)
	return rec
}

func scopeQuery(projectID *uuid.UUID) string {
	if projectID == nil {
		return ""
	}
	return "?project_id=" + projectID.String()
}

func decodeTokens(t *testing.T, rec *httptest.ResponseRecorder, want int) models.UserTokensOutput {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("want %d, got %d: %s", want, rec.Code, rec.Body.String())
	}
	var out models.UserTokensOutput
	mustNoErrApp(t, "decode tokens", json.Unmarshal(rec.Body.Bytes(), &out))
	if out.AccessToken == "" {
		t.Fatalf("no access token in %s", rec.Body.String())
	}
	return out
}

func wantProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, slug string) {
	t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String(), slug) {
		t.Fatalf("want %d %s, got %d: %s", status, slug, rec.Code, rec.Body.String())
	}
}

func (f *unifiedFixture) register(t *testing.T, email, password string, projectID *uuid.UUID) {
	t.Helper()
	body := `{"email":"` + email + `","password":"` + password + `"}`
	rec := f.do(t, http.MethodPost, "/auth/register"+scopeQuery(projectID), "", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s: %d %s", email, rec.Code, rec.Body.String())
	}
}

func (f *unifiedFixture) login(t *testing.T, email, password string, projectID *uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"email":"` + email + `","password":"` + password + `"}`
	return f.do(t, http.MethodPost, "/auth/login"+scopeQuery(projectID), "", body)
}

func (f *unifiedFixture) actorByEmail(t *testing.T, email string, projectID *uuid.UUID) *models.Actor {
	t.Helper()
	a, err := f.r.Actors.GetByEmail(context.Background(), email, projectID)
	mustNoErrApp(t, "actor by email "+email, err)
	return a
}

func stateFromURL(t *testing.T, raw string) string {
	t.Helper()
	var body struct {
		URL string `json:"url"`
	}
	mustNoErrApp(t, "decode connect", json.Unmarshal([]byte(raw), &body))
	u, err := url.Parse(body.URL)
	mustNoErrApp(t, "parse connect url", err)
	state := u.Query().Get("state")
	if state == "" {
		t.Fatalf("no state in %s", body.URL)
	}
	return state
}

// signInState starts a sign-in and returns its state.
func (f *unifiedFixture) signInState(t *testing.T, provider string, projectID *uuid.UUID) string {
	t.Helper()
	rec := f.do(t, http.MethodGet, "/auth/"+provider+"/connect"+scopeQuery(projectID), "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body.String())
	}
	return stateFromURL(t, rec.Body.String())
}

// oauthSignIn runs a google connect and callback for the provider account
// the fake provider currently serves.
func (f *unifiedFixture) oauthSignIn(t *testing.T, projectID *uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	state := f.signInState(t, "google", projectID)
	return f.do(t, http.MethodGet, "/auth/google/callback?code=c&state="+state, "", "")
}

// linkState starts a google link flow for the bearer and returns its state.
func (f *unifiedFixture) linkState(t *testing.T, bearer string) string {
	t.Helper()
	rec := f.do(t, http.MethodGet, "/auth/identities/google/connect", bearer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("link connect: %d %s", rec.Code, rec.Body.String())
	}
	return stateFromURL(t, rec.Body.String())
}

func (f *unifiedFixture) linkCallback(t *testing.T, provider, bearer, state string) *httptest.ResponseRecorder {
	t.Helper()
	return f.do(t, http.MethodPost, "/auth/identities/"+provider+"/callback", bearer, `{"code":"c","state":"`+state+`"}`)
}

func (f *unifiedFixture) introspect(t *testing.T, bearer string) models.Identity {
	t.Helper()
	rec := f.do(t, http.MethodGet, "/auth/introspect", bearer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("introspect: %d %s", rec.Code, rec.Body.String())
	}
	var ident models.Identity
	mustNoErrApp(t, "decode identity", json.Unmarshal(rec.Body.Bytes(), &ident))
	return ident
}

func (f *unifiedFixture) countHumans(t *testing.T, email string, projectID *uuid.UUID) int {
	t.Helper()
	var n int
	err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM actors WHERE type = 'human' AND LOWER(email) = LOWER($1) AND project_id IS NOT DISTINCT FROM $2`,
		email, projectID).Scan(&n)
	mustNoErrApp(t, "count humans", err)
	return n
}

func (f *unifiedFixture) identities(t *testing.T, bearer string) []models.LinkedIdentity {
	t.Helper()
	rec := f.do(t, http.MethodGet, "/auth/identities", bearer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list identities: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Items []models.LinkedIdentity `json:"items"`
	}
	mustNoErrApp(t, "decode identities", json.Unmarshal(rec.Body.Bytes(), &body))
	if strings.Contains(rec.Body.String(), "token") {
		t.Fatalf("identities must not expose tokens: %s", rec.Body.String())
	}
	return body.Items
}

func scopes(f *unifiedFixture) []struct {
	name string
	id   *uuid.UUID
} {
	return []struct {
		name string
		id   *uuid.UUID
	}{{"platform", nil}, {"project", &f.project.ID}}
}

// A verified password account gets the provider linked on its first OAuth
// sign-in with the same email: no second account, the password still works
// and has_password stays true on every response.
func TestOAuthAutoLinksVerifiedPasswordAccount(t *testing.T) {
	f := newUnifiedFixture(t)
	for _, sc := range scopes(f) {
		t.Run(sc.name, func(t *testing.T) {
			email := "verified-" + sc.name + "@example.com"
			f.register(t, email, "S3curePassw0rd!", sc.id)
			actor := f.actorByEmail(t, email, sc.id)
			mustNoErrApp(t, "verify", f.r.Actors.SetVerifiedAt(context.Background(), actor.ID, time.Now()))

			login := decodeTokens(t, f.login(t, email, "S3curePassw0rd!", sc.id), http.StatusOK)
			if !login.HasPassword {
				t.Fatal("login must report has_password true")
			}

			f.provider.as("google-verified-"+sc.name, strings.ToUpper(email[:1])+email[1:])
			cb := decodeTokens(t, f.oauthSignIn(t, sc.id), http.StatusCreated)
			if !cb.HasPassword {
				t.Fatal("callback into a verified password account must report has_password true")
			}
			ident := f.introspect(t, cb.AccessToken)
			if ident.Sub.ID != actor.ID || !ident.HasPassword {
				t.Fatalf("callback must sign in to the existing account with a password, got %+v", ident)
			}
			if n := f.countHumans(t, email, sc.id); n != 1 {
				t.Fatalf("want one account per email, got %d", n)
			}
			ids := f.identities(t, cb.AccessToken)
			if len(ids) != 1 || ids[0].Provider != models.GoogleIdentityProvider {
				t.Fatalf("want google linked, got %+v", ids)
			}
			// Signing in again with the provider finds the linked identity.
			again := decodeTokens(t, f.oauthSignIn(t, sc.id), http.StatusCreated)
			if f.introspect(t, again.AccessToken).Sub.ID != actor.ID {
				t.Fatal("second OAuth sign-in must reach the same account")
			}
			decodeTokens(t, f.login(t, email, "S3curePassw0rd!", sc.id), http.StatusOK)
			if f.backfills.count(actor.ID) != 0 {
				t.Fatal("a verified account was already backfilled at verification")
			}
		})
	}
}

// An unverified password pre-registration loses its password when the
// email's owner signs in with OAuth: the account is verified, the
// pre-registered password and every earlier session stop working, and the
// owner is held by the password-setup gate until setting a fresh password.
func TestOAuthAutoLinkClearsUnverifiedPassword(t *testing.T) {
	f := newUnifiedFixture(t)
	for _, sc := range scopes(f) {
		t.Run(sc.name, func(t *testing.T) {
			email := "squatted-" + sc.name + "@example.com"
			f.register(t, email, "Squatter123!", sc.id)
			squatter := decodeTokens(t, f.login(t, email, "Squatter123!", sc.id), http.StatusOK)
			actor := f.actorByEmail(t, email, sc.id)

			f.provider.as("google-owner-"+sc.name, email)
			cb := decodeTokens(t, f.oauthSignIn(t, sc.id), http.StatusCreated)
			if cb.HasPassword {
				t.Fatal("callback must report has_password false after clearing the password")
			}

			after := f.actorByEmail(t, email, sc.id)
			if after.ID != actor.ID || after.PasswordHash != nil || after.VerifiedAt == nil {
				t.Fatalf("want same account, no password, verified; got %+v", after)
			}
			wantProblem(t, f.login(t, email, "Squatter123!", sc.id), http.StatusUnauthorized, "invalid-credentials")
			wantProblem(t, f.do(t, http.MethodGet, "/auth/introspect", squatter.AccessToken, ""), http.StatusUnauthorized, "token-revoked")
			wantProblem(t, f.do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", squatter.RefreshToken), http.StatusUnauthorized, "token-revoked")

			wantBackfills := 0
			if sc.id == nil {
				wantBackfills = 1
			}
			if got := f.backfills.count(actor.ID); got != wantBackfills {
				t.Fatalf("invitation backfills = %d, want %d", got, wantBackfills)
			}

			// The gate holds the owner until a password is set.
			wantProblem(t, f.do(t, http.MethodGet, "/auth/identities", cb.AccessToken, ""), http.StatusForbidden, "password-setup-required")
			if f.introspect(t, cb.AccessToken).HasPassword {
				t.Fatal("introspect must report has_password false")
			}
			set := decodeTokens(t, f.do(t, http.MethodPost, "/auth/set-password", cb.AccessToken, `{"password":"Owner-Passw0rd!"}`), http.StatusOK)
			if !set.HasPassword {
				t.Fatal("set-password must answer has_password true")
			}
			wantProblem(t, f.do(t, http.MethodGet, "/auth/introspect", cb.AccessToken, ""), http.StatusUnauthorized, "token-revoked")
			if len(f.identities(t, set.AccessToken)) != 1 {
				t.Fatal("the new token must pass the gate and list google")
			}
			wantProblem(t, f.do(t, http.MethodPost, "/auth/set-password", set.AccessToken, `{"password":"Another-Passw0rd!"}`), http.StatusConflict, "password-already-set")
			decodeTokens(t, f.login(t, email, "Owner-Passw0rd!", sc.id), http.StatusOK)
		})
	}
}

// A first-time provider account with no account for its email signs up as
// before: no password, verified, held by the gate; a later sign-in reaches
// the same account.
func TestOAuthSignUpThenSignIn(t *testing.T) {
	f := newUnifiedFixture(t)
	for _, sc := range scopes(f) {
		t.Run(sc.name, func(t *testing.T) {
			email := "fresh-" + sc.name + "@example.com"
			f.provider.as("google-fresh-"+sc.name, email)
			first := decodeTokens(t, f.oauthSignIn(t, sc.id), http.StatusCreated)
			if first.HasPassword {
				t.Fatal("an OAuth sign-up has no password")
			}
			second := decodeTokens(t, f.oauthSignIn(t, sc.id), http.StatusCreated)
			a, b := f.introspect(t, first.AccessToken), f.introspect(t, second.AccessToken)
			if a.Sub.ID != b.Sub.ID || a.HasPassword {
				t.Fatalf("want the same account without a password, got %+v / %+v", a, b)
			}
			actor := f.actorByEmail(t, email, sc.id)
			if actor.VerifiedAt == nil || actor.AuthMethod != models.GoogleAuthMethod {
				t.Fatalf("want verified google account, got %+v", actor)
			}
			// Password registration for the same email is now taken.
			rec := f.do(t, http.MethodPost, "/auth/register"+scopeQuery(sc.id), "", `{"email":"`+email+`","password":"S3curePassw0rd!"}`)
			wantProblem(t, rec, http.StatusConflict, "email-taken-for-scope")
		})
	}
}

// A provider that does not vouch for the email links nothing: the existing
// account keeps its password and the sign-in is refused.
func TestOAuthUnverifiedProviderEmailDoesNotLink(t *testing.T) {
	f := newUnifiedFixture(t)
	email := "unvouched@example.com"
	f.register(t, email, "S3curePassw0rd!", nil)
	f.provider.asUnverified("google-unvouched", email)
	wantProblem(t, f.oauthSignIn(t, nil), http.StatusConflict, "email-taken-for-scope")
	if f.actorByEmail(t, email, nil).PasswordHash == nil {
		t.Fatal("the password must survive")
	}
}

// Auto-linking keeps PR 7's deactivation rules: within the grace window the
// account comes back, past it the sign-in is refused.
func TestOAuthAutoLinkDeactivatedAccount(t *testing.T) {
	f := newUnifiedFixture(t)
	ctx := context.Background()

	email := "paused@example.com"
	f.register(t, email, "S3curePassw0rd!", nil)
	actor := f.actorByEmail(t, email, nil)
	mustNoErrApp(t, "verify", f.r.Actors.SetVerifiedAt(ctx, actor.ID, time.Now()))
	mustNoErrApp(t, "deactivate", f.r.Actors.Deactivate(ctx, actor.ID))
	f.provider.as("google-paused", email)
	decodeTokens(t, f.oauthSignIn(t, nil), http.StatusCreated)
	if f.actorByEmail(t, email, nil).DeactivatedAt != nil {
		t.Fatal("an OAuth sign-in within the grace window must reactivate the account")
	}

	gone := "gone@example.com"
	f.register(t, gone, "S3curePassw0rd!", nil)
	goneActor := f.actorByEmail(t, gone, nil)
	_, err := f.pool.Exec(ctx, `UPDATE actors SET verified_at = NOW(), deactivated_at = NOW() - INTERVAL '31 days' WHERE id = $1`, goneActor.ID)
	mustNoErrApp(t, "age deactivation", err)
	f.provider.as("google-gone", gone)
	wantProblem(t, f.oauthSignIn(t, nil), http.StatusUnauthorized, "invalid-credentials")
	ids, err := f.r.ExternalIdentities.ListByActor(ctx, goneActor.ID)
	mustNoErrApp(t, "list", err)
	if len(ids) != 0 {
		t.Fatal("nothing may be linked to an account past its grace window")
	}
}

// The gate refuses a password-less human everywhere but the allowlist.
func TestPasswordSetupGateAllowlist(t *testing.T) {
	f := newUnifiedFixture(t)
	f.provider.as("google-gated", "gated@example.com")
	pair := decodeTokens(t, f.oauthSignIn(t, nil), http.StatusCreated)

	wantProblem(t, f.do(t, http.MethodGet, "/me/notifications", pair.AccessToken, ""), http.StatusForbidden, "password-setup-required")
	wantProblem(t, f.do(t, http.MethodGet, "/auth/identities", pair.AccessToken, ""), http.StatusForbidden, "password-setup-required")
	wantProblem(t, f.do(t, http.MethodPost, "/auth/change-password", pair.AccessToken, `{"current_password":"x","new_password":"S3curePassw0rd!"}`), http.StatusForbidden, "password-setup-required")

	if f.introspect(t, pair.AccessToken).HasPassword {
		t.Fatal("introspect is allowlisted and reports has_password false")
	}
	refreshed := decodeTokens(t, f.do(t, http.MethodPost, "/auth/refresh", "", "", "Refresh-Token", pair.RefreshToken), http.StatusOK)
	if refreshed.HasPassword {
		t.Fatal("refresh is allowlisted and still reports has_password false")
	}
	if rec := f.do(t, http.MethodPost, "/auth/logout", refreshed.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout is allowlisted, got %d %s", rec.Code, rec.Body.String())
	}
	other := decodeTokens(t, f.oauthSignIn(t, nil), http.StatusCreated)
	if rec := f.do(t, http.MethodPost, "/auth/logout-all", other.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout-all is allowlisted, got %d %s", rec.Code, rec.Body.String())
	}

	// A password set elsewhere frees a still-flagged token at once.
	time.Sleep(time.Second) // past logout-all's session cutoff second
	fresh := decodeTokens(t, f.oauthSignIn(t, nil), http.StatusCreated)
	stale := decodeTokens(t, f.oauthSignIn(t, nil), http.StatusCreated)
	decodeTokens(t, f.do(t, http.MethodPost, "/auth/set-password", fresh.AccessToken, `{"password":"S3curePassw0rd!"}`), http.StatusOK)
	if rec := f.do(t, http.MethodGet, "/me/export", stale.AccessToken, ""); rec.Code != http.StatusOK {
		t.Fatalf("a flagged token must pass once the password exists, got %d %s", rec.Code, rec.Body.String())
	}
	if !f.introspect(t, stale.AccessToken).HasPassword {
		t.Fatal("introspect must re-read a flagged token's actor")
	}
}

// Explicit linking: list, link, idempotent relink, the CSRF and ownership
// guards, and unlinking with its last-sign-in-method guard.
func TestExplicitIdentityLinking(t *testing.T) {
	f := newUnifiedFixture(t)
	ctx := context.Background()

	email := "linker@example.com"
	f.register(t, email, "S3curePassw0rd!", nil)
	alice := decodeTokens(t, f.login(t, email, "S3curePassw0rd!", nil), http.StatusOK)
	f.register(t, "bob@example.com", "S3curePassw0rd!", nil)
	bob := decodeTokens(t, f.login(t, "bob@example.com", "S3curePassw0rd!", nil), http.StatusOK)
	if len(f.identities(t, alice.AccessToken)) != 0 {
		t.Fatal("a password account starts with no linked provider")
	}

	// Link a provider account with an unrelated email.
	f.provider.as("google-alice", "alice.personal@gmail.com")
	state := f.linkState(t, alice.AccessToken)
	if rec := f.linkCallback(t, "google", alice.AccessToken, state); rec.Code != http.StatusCreated {
		t.Fatalf("link: %d %s", rec.Code, rec.Body.String())
	}
	ids := f.identities(t, alice.AccessToken)
	if len(ids) != 1 || ids[0].Provider != models.GoogleIdentityProvider || ids[0].CreatedAt.IsZero() {
		t.Fatalf("want google linked, got %+v", ids)
	}
	// Signing in with it now reaches alice.
	signIn := decodeTokens(t, f.oauthSignIn(t, nil), http.StatusCreated)
	aliceID := f.introspect(t, alice.AccessToken).Sub.ID
	if f.introspect(t, signIn.AccessToken).Sub.ID != aliceID {
		t.Fatal("the linked provider must sign in to alice")
	}
	// Relinking the same provider account is a no-op.
	if rec := f.linkCallback(t, "google", alice.AccessToken, f.linkState(t, alice.AccessToken)); rec.Code != http.StatusCreated {
		t.Fatalf("relink: %d %s", rec.Code, rec.Body.String())
	}

	// A state alice started cannot be redeemed by bob (forged redirect).
	stolen := f.linkState(t, alice.AccessToken)
	wantProblem(t, f.linkCallback(t, "google", bob.AccessToken, stolen), http.StatusBadRequest, "oauth-state-mismatch")
	// A sign-in state is not a link state, and a link state signs no one in.
	wantProblem(t, f.linkCallback(t, "google", bob.AccessToken, f.signInState(t, "google", nil)), http.StatusBadRequest, "oauth-state-mismatch")
	linkOnly := f.linkState(t, bob.AccessToken)
	wantProblem(t, f.do(t, http.MethodGet, "/auth/google/callback?code=c&state="+linkOnly, "", ""), http.StatusBadRequest, "oauth-state-mismatch")
	// A link state is bound to its provider too.
	wantProblem(t, f.linkCallback(t, "github", bob.AccessToken, f.linkState(t, bob.AccessToken)), http.StatusBadRequest, "oauth-state-mismatch")

	// Alice's google account cannot be linked to bob.
	wantProblem(t, f.linkCallback(t, "google", bob.AccessToken, f.linkState(t, bob.AccessToken)), http.StatusConflict, "identity-linked-to-another-account")
	// A second google account for alice is refused.
	f.provider.as("google-alice-2", "alice.work@gmail.com")
	wantProblem(t, f.linkCallback(t, "google", alice.AccessToken, f.linkState(t, alice.AccessToken)), http.StatusConflict, "provider-already-linked")

	// Alice has a password, so she may unlink her only provider.
	if rec := f.do(t, http.MethodDelete, "/auth/identities/google", alice.AccessToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("unlink: %d %s", rec.Code, rec.Body.String())
	}
	wantProblem(t, f.do(t, http.MethodDelete, "/auth/identities/google", alice.AccessToken, ""), http.StatusNotFound, "not-found")

	// A password-less account keeps its last provider.
	f.provider.as("google-carol", "carol@example.com")
	carol := decodeTokens(t, f.oauthSignIn(t, nil), http.StatusCreated)
	carolID := f.introspect(t, carol.AccessToken).Sub.ID
	carolCtx := models.WithIdentity(ctx, &models.Identity{
		Sub:  models.Subject{ID: carolID, Type: models.HumanActorType},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
	_, err := f.r.ExternalIdentities.Create(ctx, models.ActorExternalIdentities{
		ActorID: carolID, Provider: models.GithubIdentityProvider, Subject: "github-carol",
	})
	mustNoErrApp(t, "seed github", err)
	mustNoErrApp(t, "unlink one of two", f.oauthOps.UnlinkIdentity(carolCtx, "github"))
	err = f.oauthOps.UnlinkIdentity(carolCtx, "google")
	if !errors.Is(err, errs.ErrLastSignInMethod) {
		t.Fatalf("want last-sign-in-method, got %v", err)
	}
	// The HTTP route answers the gate first for such an account.
	wantProblem(t, f.do(t, http.MethodDelete, "/auth/identities/google", carol.AccessToken, ""), http.StatusForbidden, "password-setup-required")
}
