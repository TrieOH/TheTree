package oauth_providers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/tos"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"
	"lib/oauth"

	"github.com/TrieOH/ts/kit/database"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
	"golang.org/x/oauth2"
	"resty.dev/v3"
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
			"id": "subject-1", "email": "user@example.com",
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

// oauthRepos bundles the per-test mockio mocks backing the operations for
// the OAuth flow. Each test creates its own via newOAuthOps and stubs them
// inline.
type oauthRepos struct {
	actors    ports.ActorRepo
	projects  ports.ProjectRepo
	keys      ports.CryptoKeysRepo
	blacklist ports.BlacklistRepo
	external  ports.ExternalIdentitiesRepo
	providers ports.ProjectOAuthProvidersRepo
	states    ports.OAuthLoginStatesRepo
	tos       ports.TosRepo
}

// newOAuthOps creates a fresh set of per-test mocks and wires the
// operations over them, with the provider metadata and HTTP client
// pointed at a local test server.
func newOAuthOps(t *testing.T) (*Operations, *oauthRepos) {
	t.Helper()
	ctrl := mock.NewMockController(t)
	r := &oauthRepos{
		actors:    mock.Mock[ports.ActorRepo](ctrl),
		projects:  mock.Mock[ports.ProjectRepo](ctrl),
		keys:      mock.Mock[ports.CryptoKeysRepo](ctrl),
		blacklist: mock.Mock[ports.BlacklistRepo](ctrl),
		external:  mock.Mock[ports.ExternalIdentitiesRepo](ctrl),
		providers: mock.Mock[ports.ProjectOAuthProvidersRepo](ctrl),
		states:    mock.Mock[ports.OAuthLoginStatesRepo](ctrl),
		tos:       mock.Mock[ports.TosRepo](ctrl),
	}
	ops := New(Deps{
		Providers:   r.providers,
		LoginStates: r.states,
		Projects:    r.projects,
		External:    r.external,
		Actors:      r.actors,
		Authz:       authz.New(mock.Mock[ports.OrganizationRepo](ctrl), r.projects, mock.Mock[ports.PlatformRolesRepo](ctrl)),
		Tokens:      tokens.NewManager(r.keys, r.blacklist, r.actors, mock.Mock[ports.ProjectRepo](ctrl), tokens.Config{Vault: testVault}),
		Tos:         newTosOpsWith(ctrl, r.tos),
		Client:      resty.New(),
		Meta:        testProviderMeta(t),
		Tx:          database.NoTx{},
		Vault:       testVault,
	})
	return ops, r
}

// newTosOps builds a tos operations over per-test mockio repos.
func newTosOps(ctrl *matchers.MockController) *tos.Operations {
	return newTosOpsWith(ctrl, mock.Mock[ports.TosRepo](ctrl))
}

// newTosOpsWith builds a tos operations over the given terms repo.
func newTosOpsWith(ctrl *matchers.MockController, repo ports.TosRepo) *tos.Operations {
	return tos.New(tos.Deps{
		Tos:      repo,
		Projects: mock.Mock[ports.ProjectRepo](ctrl),
		Actors:   mock.Mock[ports.ActorRepo](ctrl),
		Authz:    authz.New(mock.Mock[ports.OrganizationRepo](ctrl), mock.Mock[ports.ProjectRepo](ctrl), mock.Mock[ports.PlatformRolesRepo](ctrl)),
		Notifier: emails.NewTosNotifier(mock.Mock[emails.Enqueuer](ctrl)),
	})
}

func envState() models.OAuthLoginState {
	return models.OAuthLoginState{
		ID: uuid.New(), State: "state-token", Provider: models.GoogleIdentityProvider,
		ProjectID: nil, ExpiresAt: time.Now().Add(time.Hour),
	}
}

func projectState(projectID uuid.UUID) models.OAuthLoginState {
	return models.OAuthLoginState{
		ID: uuid.New(), State: "state-token", Provider: models.GoogleIdentityProvider,
		ProjectID: &projectID, ExpiresAt: time.Now().Add(time.Hour),
	}
}

// encryptedProjectSecret is a real encrypted "proj-secret" so the
// connect/callback path exercises decryption.
func encryptedProjectSecret(t *testing.T) string {
	t.Helper()
	enc, err := testVault.EncryptPrivateKey([]byte("proj-secret"))
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	return enc
}

// ── mint helpers (pure crypto, no mocks) ─────────────────────────────────

func testActor() models.Actor {
	email := new("actor@trieoh.com")
	return models.Actor{ID: uuid.New(), Email: email, Type: models.HumanActorType}
}

// mintPayload builds the signing string (header.payload) of a token, the
// same way the service's newAccessToken/newRefreshToken do.
func mintPayload(t *testing.T, claims jwt.Claims, kid uuid.UUID) []byte {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	token.Header["kid"] = kid
	payload, err := token.SigningString()
	if err != nil {
		t.Fatalf("SigningString: %v", err)
	}
	return []byte(payload)
}

// testPair is a freshly signed access/refresh pair plus the key and actor
// they were minted for. Pure crypto — no mocks involved.
type testPair struct {
	accessToken, refreshToken string
	accessJTI, refreshJTI     uuid.UUID
	key                       models.CryptoKey
	kp                        *crypto.KeyPair
	actor                     models.Actor
}

func mintPair(t *testing.T) *testPair {
	t.Helper()
	kp, err := testVault.GenerateKeyPair("signing")
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	keyID := uuid.New()
	actor := testActor()
	key := models.CryptoKey{
		ID: keyID, Type: models.SigningCryptoKeyType, Status: models.CryptoKeyStatusActive,
		PublicKey: kp.Public, EncryptedPrivateKey: kp.EncryptedPrivate, Algorithm: kp.Algorithm,
	}

	accessJTI, refreshJTI := uuid.New(), uuid.New()
	accessPayload := mintPayload(t, models.AccessClaims{
		Sub:       models.AccessSub{ID: actor.ID, ProjectID: actor.ProjectID, Email: actor.Email, Type: actor.Type},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
		Issuer:    "test-issuer", ID: accessJTI.String(), IssuedAt: jwt.NewNumericDate(time.Now()),
	}, keyID)
	refreshPayload := mintPayload(t, models.RefreshClaims{
		Sub:       models.RefreshSub{ID: actor.ID, ProjectID: actor.ProjectID, AccessJTI: accessJTI},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
		Issuer:    "test-issuer", ID: refreshJTI.String(), IssuedAt: jwt.NewNumericDate(time.Now()),
	}, keyID)
	accessToken, err := testVault.SignToken(accessPayload, kp)
	if err != nil {
		t.Fatalf("SignToken access: %v", err)
	}
	refreshToken, err := testVault.SignToken(refreshPayload, kp)
	if err != nil {
		t.Fatalf("SignToken refresh: %v", err)
	}
	return &testPair{
		accessToken: accessToken, refreshToken: refreshToken,
		accessJTI: accessJTI, refreshJTI: refreshJTI,
		key: key, kp: kp, actor: actor,
	}
}

// ── Connect ──────────────────────────────────────────────────────────────

func TestConnectPlatformUsesEnvCredentials(t *testing.T) {
	ops, r := newOAuthOps(t)
	ops.PlatformCreds = platformGoogle
	var created []models.OAuthLoginState
	mock.When(r.states.CreateState(mock.AnyContext(), mock.Any[models.OAuthLoginState]())).
		ThenAnswer(func(args []any) []any {
			s := args[1].(models.OAuthLoginState)
			created = append(created, s)
			return []any{&s, nil}
		})

	connectURL, err := ops.Connect(context.Background(), "google", nil, false)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	parsed, err := url.Parse(connectURL)
	if err != nil {
		t.Fatalf("parse connect url: %v", err)
	}
	if got := parsed.Query().Get("client_id"); got != "platform-id" {
		t.Fatalf("client_id = %q, want %q", got, "platform-id")
	}
	state := parsed.Query().Get("state")
	if state == "" {
		t.Fatal("state param must be present")
	}
	if len(created) != 1 {
		t.Fatalf("state rows created = %d, want 1", len(created))
	}
	if created[0].ProjectID != nil {
		t.Fatalf("platform state must not carry a project, got %v", created[0].ProjectID)
	}
	if created[0].State != state {
		t.Fatalf("stored state %q != URL state %q", created[0].State, state)
	}
}

func TestConnectProjectUsesProjectCredentials(t *testing.T) {
	projectID := uuid.New()
	ops, r := newOAuthOps(t)
	mock.When(r.projects.GetByID(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(&models.Project{ID: projectID}, nil)
	row := models.ProjectOAuthProviders{
		ID: uuid.New(), ProjectID: projectID, Provider: models.GoogleIdentityProvider,
		ClientID: "proj-client-id", EncryptedClientSecret: encryptedProjectSecret(t), Enabled: true,
		CallbackURL: "https://myapp.example.com/auth/callback",
	}
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(&row, nil)
	var created []models.OAuthLoginState
	mock.When(r.states.CreateState(mock.AnyContext(), mock.Any[models.OAuthLoginState]())).
		ThenAnswer(func(args []any) []any {
			s := args[1].(models.OAuthLoginState)
			created = append(created, s)
			return []any{&s, nil}
		})

	connectURL, err := ops.Connect(context.Background(), "google", &projectID, true)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	parsed, err := url.Parse(connectURL)
	if err != nil {
		t.Fatalf("parse connect url: %v", err)
	}
	if got := parsed.Query().Get("client_id"); got != "proj-client-id" {
		t.Fatalf("client_id = %q, want %q", got, "proj-client-id")
	}
	if got := parsed.Query().Get("redirect_uri"); got != row.CallbackURL {
		t.Fatalf("redirect_uri = %q, want the project callback_url %q", got, row.CallbackURL)
	}
	if len(created) != 1 || created[0].ProjectID == nil || *created[0].ProjectID != projectID {
		t.Fatalf("state must carry the project, got %+v", created)
	}
}

func TestConnectRecordsTosVersionOnState(t *testing.T) {
	projectID := uuid.New()
	ops, r := newOAuthOps(t)
	mock.When(r.projects.GetByID(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(&models.Project{ID: projectID}, nil)
	mock.When(r.tos.GetCurrent(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(&models.TermsOfService{ID: uuid.New(), ProjectID: projectID, Version: 3}, nil)
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(&models.ProjectOAuthProviders{
			ID: uuid.New(), ProjectID: projectID, Provider: models.GoogleIdentityProvider,
			ClientID: "proj-client-id", EncryptedClientSecret: encryptedProjectSecret(t), Enabled: true,
		}, nil)
	created := mock.Captor[models.OAuthLoginState]()
	mock.When(r.states.CreateState(mock.AnyContext(), created.Capture())).
		ThenAnswer(func(args []any) []any {
			s := new(args[1].(models.OAuthLoginState))
			return []any{s, nil}
		})

	_, err := ops.Connect(context.Background(), "google", &projectID, true)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if got := created.Last().TosVersion; got == nil || *got != 3 {
		t.Fatalf("state must carry the terms version the user agreed to (3), got %v", got)
	}
}

func TestConnectDisabledProviderStillReturnsURL(t *testing.T) {
	projectID := uuid.New()
	ops, r := newOAuthOps(t)
	mock.When(r.projects.GetByID(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(&models.Project{ID: projectID}, nil)
	row := models.ProjectOAuthProviders{
		ID: uuid.New(), ProjectID: projectID, Provider: models.GoogleIdentityProvider,
		ClientID: "proj-client-id", EncryptedClientSecret: encryptedProjectSecret(t), Enabled: false,
	}
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(&row, nil)
	mock.When(r.states.CreateState(mock.AnyContext(), mock.Any[models.OAuthLoginState]())).
		ThenAnswer(func(args []any) []any {
			s := new(args[1].(models.OAuthLoginState))
			return []any{s, nil}
		})

	_, err := ops.Connect(context.Background(), "google", &projectID, true)
	if err != nil {
		t.Fatalf("disabled provider must still issue a connect URL, got %v", err)
	}
}

func TestConnectProviderNotConfigured(t *testing.T) {
	projectID := uuid.New()
	ops, r := newOAuthOps(t)
	mock.When(r.projects.GetByID(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(&models.Project{ID: projectID}, nil)
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(nil, database.ErrNotFound)

	_, err := ops.Connect(context.Background(), "google", &projectID, true)
	if !errors.As(err, new(*errs.ProviderNotConfiguredError)) {
		t.Fatalf("want bad request, got %v", err)
	}
}

func TestConnectUnknownProject(t *testing.T) {
	projectID := uuid.New()
	ops, r := newOAuthOps(t)
	mock.When(r.projects.GetByID(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(nil, database.ErrNotFound)

	_, err := ops.Connect(context.Background(), "google", &projectID, true)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestConnectUnsupportedProvider(t *testing.T) {
	ops, _ := newOAuthOps(t)

	_, err := ops.Connect(context.Background(), "x", nil, false)
	if !errors.As(err, new(*errs.UnsupportedProviderError)) {
		t.Fatalf("want bad request, got %v", err)
	}
}

// ── Callback ─────────────────────────────────────────────────────────────

func TestCallbackSignupNewIdentity(t *testing.T) {
	pair := mintPair(t)
	ops, r := newOAuthOps(t)
	ops.PlatformCreds = platformGoogle
	state := envState()
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	mock.When(r.external.GetByProviderAndSubject(mock.AnyContext(), mock.Equal("google"), mock.Equal("subject-1"), mock.Equal(state.ProjectID))).
		ThenReturn(nil, database.ErrNotFound)
	captor := mock.Captor[models.Actor]()
	mock.When(r.actors.Register(mock.AnyContext(), captor.Capture())).
		ThenAnswer(func(args []any) []any {
			a := args[1].(models.Actor)
			a.ID = uuid.New()
			return []any{&a, nil}
		})
	mock.When(r.external.Create(mock.AnyContext(), mock.Any[models.ActorExternalIdentities]())).
		ThenAnswer(func(args []any) []any {
			e := new(args[1].(models.ActorExternalIdentities))
			return []any{e, nil}
		})
	mock.When(r.keys.GetActive(mock.AnyContext(), mock.Equal(models.SigningCryptoKeyType), mock.Any[*uuid.UUID]())).
		ThenReturn(&pair.key, nil)

	out, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if err != nil {
		t.Fatalf("Callback: %v", err)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatal("want a token pair")
	}
	actor := captor.Last()
	if actor.ProjectID != nil {
		t.Fatalf("platform signup must stay platform-scoped, got %v", actor.ProjectID)
	}
	_, _ = mock.Verify(r.external, mock.Times(1)).Create(mock.AnyContext(), mock.Any[models.ActorExternalIdentities]())
	_ = mock.Verify(r.states, mock.Times(1)).DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())
}

func TestCallbackProjectSignupScopesActorToProject(t *testing.T) {
	projectID := uuid.New()
	pair := mintPair(t)
	ops, r := newOAuthOps(t)
	state := projectState(projectID)
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(&models.ProjectOAuthProviders{
			ID: uuid.New(), ProjectID: projectID, Provider: models.GoogleIdentityProvider,
			ClientID: "proj-client-id", EncryptedClientSecret: encryptedProjectSecret(t), Enabled: true,
		}, nil)
	mock.When(r.external.GetByProviderAndSubject(mock.AnyContext(), mock.Equal("google"), mock.Equal("subject-1"), mock.Equal(state.ProjectID))).
		ThenReturn(nil, database.ErrNotFound)
	captor := mock.Captor[models.Actor]()
	mock.When(r.actors.Register(mock.AnyContext(), captor.Capture())).
		ThenAnswer(func(args []any) []any {
			a := args[1].(models.Actor)
			a.ID = uuid.New()
			return []any{&a, nil}
		})
	mock.When(r.external.Create(mock.AnyContext(), mock.Any[models.ActorExternalIdentities]())).
		ThenAnswer(func(args []any) []any {
			e := new(args[1].(models.ActorExternalIdentities))
			return []any{e, nil}
		})
	mock.When(r.keys.GetActive(mock.AnyContext(), mock.Equal(models.SigningCryptoKeyType), mock.Any[*uuid.UUID]())).
		ThenReturn(&pair.key, nil)

	out, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if err != nil {
		t.Fatalf("Callback: %v", err)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatal("want a token pair")
	}
	actor := captor.Last()
	if actor.ProjectID == nil || *actor.ProjectID != projectID {
		t.Fatalf("want actor scoped to project %s, got %v", projectID, actor.ProjectID)
	}
}

func TestCallbackExistingIdentityLogsIn(t *testing.T) {
	pair := mintPair(t)
	ops, r := newOAuthOps(t)
	ops.PlatformCreds = platformGoogle
	state := envState()
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	mock.When(r.external.GetByProviderAndSubject(mock.AnyContext(), mock.Equal("google"), mock.Equal("subject-1"), mock.Equal(state.ProjectID))).
		ThenReturn(&models.ActorExternalIdentities{ID: uuid.New(), ActorID: pair.actor.ID}, nil)
	mock.When(r.external.UpdateTokens(mock.AnyContext(), mock.Any[models.ActorExternalIdentities](), mock.Equal(state.ProjectID))).
		ThenAnswer(func(args []any) []any {
			e := new(args[1].(models.ActorExternalIdentities))
			return []any{e, nil}
		})
	mock.When(r.actors.GetByID(mock.AnyContext(), mock.Equal(pair.actor.ID))).ThenReturn(&pair.actor, nil)
	mock.When(r.keys.GetActive(mock.AnyContext(), mock.Equal(models.SigningCryptoKeyType), mock.Any[*uuid.UUID]())).
		ThenReturn(&pair.key, nil)

	out, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if err != nil {
		t.Fatalf("Callback: %v", err)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatal("want a token pair")
	}
	_, _ = mock.Verify(r.external, mock.Times(1)).UpdateTokens(mock.AnyContext(), mock.Any[models.ActorExternalIdentities](), mock.Equal(state.ProjectID))
	_, _ = mock.Verify(r.actors, mock.Times(0)).Register(mock.AnyContext(), mock.Any[models.Actor]())
}

func TestCallbackInvalidState(t *testing.T) {
	ops, r := newOAuthOps(t)
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Any[string]())).
		ThenReturn(nil, database.ErrNotFound)

	_, err := ops.Callback(context.Background(), "google", "code", "nope")
	if !errors.Is(err, errs.ErrOAuthStateNotFound) {
		t.Fatalf("want bad request, got %v", err)
	}
}

func TestCallbackProviderMismatch(t *testing.T) {
	ops, r := newOAuthOps(t)
	state := models.OAuthLoginState{
		ID: uuid.New(), State: "state-token", Provider: models.GithubIdentityProvider,
		ProjectID: nil, ExpiresAt: time.Now().Add(time.Hour),
	}
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)

	_, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if !errors.Is(err, errs.ErrOAuthStateMismatch) {
		t.Fatalf("want bad request, got %v", err)
	}
}

func TestCallbackExpiredState(t *testing.T) {
	ops, r := newOAuthOps(t)
	state := models.OAuthLoginState{
		ID: uuid.New(), State: "state-token", Provider: models.GoogleIdentityProvider,
		ProjectID: nil, ExpiresAt: time.Now().Add(-time.Hour),
	}
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)

	_, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if !errors.Is(err, errs.ErrOAuthStateExpired) {
		t.Fatalf("want bad request, got %v", err)
	}
}

func TestCallbackProviderRowDeletedMidFlight(t *testing.T) {
	projectID := uuid.New()
	ops, r := newOAuthOps(t)
	state := projectState(projectID)
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(nil, database.ErrNotFound)

	_, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if !errors.As(err, new(*errs.ProviderRemovedError)) {
		t.Fatalf("want bad request, got %v", err)
	}
	if !strings.Contains(err.Error(), "contact the project") {
		t.Fatalf("want friendly disabled message, got %q", err.Error())
	}
}

func TestCallbackDisabledBlocksNewSignup(t *testing.T) {
	projectID := uuid.New()
	ops, r := newOAuthOps(t)
	state := projectState(projectID)
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	row := models.ProjectOAuthProviders{
		ID: uuid.New(), ProjectID: projectID, Provider: models.GoogleIdentityProvider,
		ClientID: "proj-client-id", EncryptedClientSecret: encryptedProjectSecret(t), Enabled: false,
	}
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(&row, nil)
	mock.When(r.external.GetByProviderAndSubject(mock.AnyContext(), mock.Equal("google"), mock.Equal("subject-1"), mock.Equal(state.ProjectID))).
		ThenReturn(nil, database.ErrNotFound)

	_, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if !errors.As(err, new(*errs.ProviderDisabledError)) {
		t.Fatalf("want forbidden, got %v", err)
	}
	_, _ = mock.Verify(r.actors, mock.Times(0)).Register(mock.AnyContext(), mock.Any[models.Actor]())
}

func TestCallbackDisabledAllowsExistingLogin(t *testing.T) {
	projectID := uuid.New()
	pair := mintPair(t)
	ops, r := newOAuthOps(t)
	state := projectState(projectID)
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	row := models.ProjectOAuthProviders{
		ID: uuid.New(), ProjectID: projectID, Provider: models.GoogleIdentityProvider,
		ClientID: "proj-client-id", EncryptedClientSecret: encryptedProjectSecret(t), Enabled: false,
	}
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(&row, nil)
	mock.When(r.external.GetByProviderAndSubject(mock.AnyContext(), mock.Equal("google"), mock.Equal("subject-1"), mock.Equal(state.ProjectID))).
		ThenReturn(&models.ActorExternalIdentities{ID: uuid.New(), ActorID: pair.actor.ID}, nil)
	mock.When(r.external.UpdateTokens(mock.AnyContext(), mock.Any[models.ActorExternalIdentities](), mock.Equal(state.ProjectID))).
		ThenAnswer(func(args []any) []any {
			e := new(args[1].(models.ActorExternalIdentities))
			return []any{e, nil}
		})
	mock.When(r.actors.GetByID(mock.AnyContext(), mock.Equal(pair.actor.ID))).ThenReturn(&pair.actor, nil)
	mock.When(r.keys.GetActive(mock.AnyContext(), mock.Equal(models.SigningCryptoKeyType), mock.Any[*uuid.UUID]())).
		ThenReturn(&pair.key, nil)

	out, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if err != nil {
		t.Fatalf("existing identity must be able to log in on a disabled provider, got %v", err)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatal("want a token pair")
	}
	_, _ = mock.Verify(r.actors, mock.Times(0)).Register(mock.AnyContext(), mock.Any[models.Actor]())
}

// TestCallbackProjectLoginCreatesProjectActorWhenPlatformIdentityExists
// pins the scope bug: a Google account that only exists as a platform-level
// identity must NOT be reused by a project login. The scoped lookup misses
// (the platform row belongs to the NULL scope), so the callback registers a
// brand-new actor scoped to the project instead of hijacking the platform
// actor.
func TestCallbackProjectLoginCreatesProjectActorWhenPlatformIdentityExists(t *testing.T) {
	projectID := uuid.New()
	pair := mintPair(t)
	ops, r := newOAuthOps(t)
	state := projectState(projectID)
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	row := models.ProjectOAuthProviders{
		ID: uuid.New(), ProjectID: projectID, Provider: models.GoogleIdentityProvider,
		ClientID: "proj-client-id", EncryptedClientSecret: encryptedProjectSecret(t), Enabled: true,
	}
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(&row, nil)
	// The platform-scoped identity exists in the DB, but the project-scoped
	// lookup must not see it.
	mock.When(r.external.GetByProviderAndSubject(mock.AnyContext(), mock.Equal("google"), mock.Equal("subject-1"), mock.Equal(state.ProjectID))).
		ThenReturn(nil, database.ErrNotFound)
	captor := mock.Captor[models.Actor]()
	mock.When(r.actors.Register(mock.AnyContext(), captor.Capture())).
		ThenAnswer(func(args []any) []any {
			a := args[1].(models.Actor)
			a.ID = uuid.New()
			return []any{&a, nil}
		})
	mock.When(r.external.Create(mock.AnyContext(), mock.Any[models.ActorExternalIdentities]())).
		ThenAnswer(func(args []any) []any {
			e := new(args[1].(models.ActorExternalIdentities))
			return []any{e, nil}
		})
	mock.When(r.keys.GetActive(mock.AnyContext(), mock.Equal(models.SigningCryptoKeyType), mock.Any[*uuid.UUID]())).
		ThenReturn(&pair.key, nil)

	out, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if err != nil {
		t.Fatalf("Callback: %v", err)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatal("want a token pair")
	}
	actor := captor.Last()
	if actor.ProjectID == nil || *actor.ProjectID != projectID {
		t.Fatalf("project login must create a project-scoped actor, got %v", actor.ProjectID)
	}
	_, _ = mock.Verify(r.actors, mock.Times(1)).Register(mock.AnyContext(), mock.Any[models.Actor]())
	_, _ = mock.Verify(r.external, mock.Times(1)).Create(mock.AnyContext(), mock.Any[models.ActorExternalIdentities]())
}

// TestCallbackPlatformLoginCreatesPlatformActorWhenProjectIdentityExists
// is the mirror case: a platform login must never reuse an identity that
// belongs to a project.
func TestCallbackPlatformLoginCreatesPlatformActorWhenProjectIdentityExists(t *testing.T) {
	pair := mintPair(t)
	ops, r := newOAuthOps(t)
	ops.PlatformCreds = platformGoogle
	state := envState()
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	mock.When(r.external.GetByProviderAndSubject(mock.AnyContext(), mock.Equal("google"), mock.Equal("subject-1"), mock.Equal(state.ProjectID))).
		ThenReturn(nil, database.ErrNotFound)
	captor := mock.Captor[models.Actor]()
	mock.When(r.actors.Register(mock.AnyContext(), captor.Capture())).
		ThenAnswer(func(args []any) []any {
			a := args[1].(models.Actor)
			a.ID = uuid.New()
			return []any{&a, nil}
		})
	mock.When(r.external.Create(mock.AnyContext(), mock.Any[models.ActorExternalIdentities]())).
		ThenAnswer(func(args []any) []any {
			e := new(args[1].(models.ActorExternalIdentities))
			return []any{e, nil}
		})
	mock.When(r.keys.GetActive(mock.AnyContext(), mock.Equal(models.SigningCryptoKeyType), mock.Any[*uuid.UUID]())).
		ThenReturn(&pair.key, nil)

	out, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if err != nil {
		t.Fatalf("Callback: %v", err)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatal("want a token pair")
	}
	actor := captor.Last()
	if actor.ProjectID != nil {
		t.Fatalf("platform login must create a platform-scoped actor, got %v", actor.ProjectID)
	}
	_, _ = mock.Verify(r.actors, mock.Times(1)).Register(mock.AnyContext(), mock.Any[models.Actor]())
}

// stubProjectSignup wires a first-time project sign-up up to the ToS check:
// the login state (with the version seen at connect), the provider row, no
// existing identity, and actor and identity creation.
func stubProjectSignup(t *testing.T, r *oauthRepos, projectID uuid.UUID, seenTos *int) {
	t.Helper()
	state := projectState(projectID)
	state.TosVersion = seenTos
	mock.When(r.states.GetByState(mock.AnyContext(), mock.Equal(state.State))).ThenReturn(&state, nil)
	mock.When(r.states.DeleteState(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil)
	mock.When(r.providers.GetByProjectAndProvider(mock.AnyContext(), mock.Equal(projectID), mock.Equal(models.GoogleIdentityProvider))).
		ThenReturn(&models.ProjectOAuthProviders{
			ID: uuid.New(), ProjectID: projectID, Provider: models.GoogleIdentityProvider,
			ClientID: "proj-client-id", EncryptedClientSecret: encryptedProjectSecret(t), Enabled: true,
		}, nil)
	mock.When(r.external.GetByProviderAndSubject(mock.AnyContext(), mock.Equal("google"), mock.Equal("subject-1"), mock.Equal(state.ProjectID))).
		ThenReturn(nil, database.ErrNotFound)
	mock.When(r.actors.Register(mock.AnyContext(), mock.Any[models.Actor]())).
		ThenAnswer(func(args []any) []any {
			a := args[1].(models.Actor)
			a.ID = uuid.New()
			return []any{&a, nil}
		})
	mock.When(r.external.Create(mock.AnyContext(), mock.Any[models.ActorExternalIdentities]())).
		ThenAnswer(func(args []any) []any {
			e := new(args[1].(models.ActorExternalIdentities))
			return []any{e, nil}
		})
}

func TestCallbackSignupRefusedWhenTosChangedSinceConnect(t *testing.T) {
	projectID := uuid.New()
	ops, r := newOAuthOps(t)
	stubProjectSignup(t, r, projectID, new(1))
	mock.When(r.tos.GetCurrent(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(&models.TermsOfService{ID: uuid.New(), ProjectID: projectID, Version: 2}, nil)

	_, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if !errors.Is(err, errs.ErrTermsNotAccepted) {
		t.Fatalf("a sign-up whose terms changed since connect must ask for consent again, got %v", err)
	}
	_, _ = mock.Verify(r.tos, mock.Never()).RecordAcceptance(mock.AnyContext(), mock.Any[models.TosAcceptance]())
}

func TestCallbackSignupRefusedWhenTosAddedSinceConnect(t *testing.T) {
	projectID := uuid.New()
	ops, r := newOAuthOps(t)
	stubProjectSignup(t, r, projectID, nil)
	mock.When(r.tos.GetCurrent(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(&models.TermsOfService{ID: uuid.New(), ProjectID: projectID, Version: 1}, nil)

	_, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if !errors.Is(err, errs.ErrTermsNotAccepted) {
		t.Fatalf("a sign-up into terms published after connect must ask for consent, got %v", err)
	}
}

func TestCallbackSignupRecordsTosSeenAtConnect(t *testing.T) {
	projectID := uuid.New()
	pair := mintPair(t)
	ops, r := newOAuthOps(t)
	stubProjectSignup(t, r, projectID, new(2))
	mock.When(r.tos.GetCurrent(mock.AnyContext(), mock.Equal(projectID))).
		ThenReturn(&models.TermsOfService{ID: uuid.New(), ProjectID: projectID, Version: 2}, nil)
	accepted := mock.Captor[models.TosAcceptance]()
	mock.When(r.tos.RecordAcceptance(mock.AnyContext(), accepted.Capture())).
		ThenAnswer(func(args []any) []any {
			a := new(args[1].(models.TosAcceptance))
			return []any{a, nil}
		})
	mock.When(r.keys.GetActive(mock.AnyContext(), mock.Equal(models.SigningCryptoKeyType), mock.Any[*uuid.UUID]())).
		ThenReturn(&pair.key, nil)

	_, err := ops.Callback(context.Background(), "google", "code", "state-token")
	if err != nil {
		t.Fatalf("Callback: %v", err)
	}
	if got := accepted.Last(); got.TosVersion != 2 {
		t.Fatalf("want the acceptance of version 2, got %+v", got)
	}
}
