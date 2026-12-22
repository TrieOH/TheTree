package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/TrieOH/ts/kit/httpserver"

	"IdentityX/internal/authz"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/validator"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// mountLogoutServer wires the real authn service over per-test mockio
// mocks and mounts the strict server with a JWT stub that injects the
// actor's identity.
func mountLogoutServer(t *testing.T, ctrl *matchers.MockController, key models.CryptoKey, actor models.Actor, bl ports.BlacklistRepo) http.Handler {
	t.Helper()
	validator.SetupValidator()

	cryptoKeys := mock.Mock[ports.CryptoKeysRepo](ctrl)
	mock.When(cryptoKeys.GetByID(mock.AnyContext(), mock.Equal(key.ID))).ThenReturn(&key, nil)

	projects := mock.Mock[ports.ProjectRepo](ctrl)
	ops := authn.New(authn.Deps{
		Actors:        mock.Mock[ports.ActorRepo](ctrl),
		Projects:      projects,
		PlatformRoles: mock.Mock[ports.PlatformRolesRepo](ctrl),
		Tokens:        tokens.NewManager(cryptoKeys, bl, mock.Mock[ports.ActorRepo](ctrl), projects, tokens.Config{}),
		ActionTokens:  tokens.NewActionTokenManager(mock.Mock[ports.ActionTokenRepo](ctrl), []byte("test-hmac"), tokens.ActionTokenConfig{}),
		EmailSender:   mock.Mock[ports.EmailSender](ctrl),
		Legal: legal_documents.New(legal_documents.Deps{
			Legal:    mock.Mock[ports.LegalRepo](ctrl),
			Projects: projects,
			Actors:   mock.Mock[ports.ActorRepo](ctrl),
			Authz:    authz.New(mock.Mock[ports.OrganizationRepo](ctrl), projects, mock.Mock[ports.PlatformRolesRepo](ctrl)),
			Notifier: emails.NewLegalNotifier(mock.Mock[emails.Enqueuer](ctrl)),
		}),
		Tx: database.NoTx{},
	})
	st := completedSetup()
	server := serverFrom(operations{authn: ops})
	jwtStub := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := models.WithIdentity(r.Context(), &models.Identity{
				Sub:  models.Subject{ID: actor.ID, ProjectID: nil, Email: actor.Email, Type: actor.Type},
				Cred: models.Credential{Type: models.TokenCredentialType},
			})
			// Like the real JWT authenticator: the bearer token rides
			// along for the operations that act on it.
			token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			ctx = models.WithAccessToken(ctx, token)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	return newTestRouter(t, server, httpserver.Primitives{
		JWT:    jwtStub,
		APIKey: mwJWT,
		Any:    mwAnyAuth,
		Scopes: testScopeCheckers(),
	}, st)
}

// stubBlacklist creates a fresh blacklist repo mock per test: appends are
// captured, lookups report not-found.
func stubBlacklist(ctrl *matchers.MockController) (ports.BlacklistRepo, matchers.ArgumentCaptor[models.BlacklistEntry]) {
	bl := mock.Mock[ports.BlacklistRepo](ctrl)
	captor := mock.Captor[models.BlacklistEntry]()
	mock.When(bl.Append(mock.AnyContext(), captor.Capture())).ThenReturn(true, nil)
	mock.When(bl.ListActiveForVerify(mock.AnyContext(), mock.Any[[]string](), mock.Any[string]())).
		ThenReturn([]models.BlacklistEntry(nil), nil)
	return bl, captor
}

func doLogout(r http.Handler, accessToken, refreshToken string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/logout", nil)
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	if refreshToken != "" {
		req.Header.Set("Refresh-Token", refreshToken)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestLogoutHTTP(t *testing.T) {
	kp, keyID := newSigningKey(t)
	actor := testActor()
	accessJTI, refreshJTI := uuid.New(), uuid.New()
	accessToken := mintAccessToken(t, kp, keyID, accessJTI, actor)
	refreshToken := mintRefreshToken(t, kp, keyID, refreshJTI, models.RefreshClaims{
		Sub: models.RefreshSub{ID: actor.ID, ProjectID: nil, AccessJTI: accessJTI},
	})
	key := models.CryptoKey{
		ID: keyID, Type: models.SigningCryptoKeyType, Status: models.CryptoKeyStatusActive,
		PublicKey: kp.Public, EncryptedPrivateKey: kp.EncryptedPrivate, Algorithm: kp.Algorithm,
	}

	tests := []struct {
		name         string
		accessToken  string
		refreshToken string
		wantCode     int
		wantEntries  int
	}{
		{
			name:        "the access token alone is enough",
			accessToken: accessToken,
			wantCode:    http.StatusNoContent,
			wantEntries: 1,
		},
		{
			// The one entry ends the refresh token too: it carries the
			// access token's jti.
			name:         "logout blacklists the session's access token",
			accessToken:  accessToken,
			refreshToken: refreshToken,
			wantCode:     http.StatusNoContent,
			wantEntries:  1,
		},
		{
			name:         "invalid access token rejected",
			accessToken:  "garbage",
			refreshToken: refreshToken,
			wantCode:     http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := mock.NewMockController(t)
			bl, captor := stubBlacklist(ctrl)
			r := mountLogoutServer(t, ctrl, key, actor, bl)

			rec := doLogout(r, tt.accessToken, tt.refreshToken)
			if rec.Code != tt.wantCode {
				t.Fatalf("want %d, got %d %s", tt.wantCode, rec.Code, rec.Body.String())
			}
			if got := len(captor.Values()); got != tt.wantEntries {
				t.Fatalf("want %d blacklist entries, got %d: %v", tt.wantEntries, got, captor.Values())
			}
		})
	}
}

// TestLogoutEndToEndBody pins the success shape: 204, no body.
func TestLogoutEndToEndBody(t *testing.T) {
	ctrl := mock.NewMockController(t)
	kp, keyID := newSigningKey(t)
	actor := testActor()
	accessJTI, refreshJTI := uuid.New(), uuid.New()
	accessToken := mintAccessToken(t, kp, keyID, accessJTI, actor)
	refreshToken := mintRefreshToken(t, kp, keyID, refreshJTI, models.RefreshClaims{
		Sub: models.RefreshSub{ID: actor.ID, ProjectID: nil, AccessJTI: accessJTI},
	})
	key := models.CryptoKey{
		ID: keyID, Type: models.SigningCryptoKeyType, Status: models.CryptoKeyStatusActive,
		PublicKey: kp.Public, EncryptedPrivateKey: kp.EncryptedPrivate, Algorithm: kp.Algorithm,
	}
	bl, _ := stubBlacklist(ctrl)
	r := mountLogoutServer(t, ctrl, key, actor, bl)

	rec := doLogout(r, accessToken, refreshToken)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("want 204, got %d %s", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("want no body, got %s", rec.Body.String())
	}
}
