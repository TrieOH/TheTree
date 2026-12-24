package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TrieOH/ts/kit/httpserver"

	"IdentityX/internal/features/authn"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/validator"
)

// mountLogoutServer mounts the strict server over the real authn service,
// with a JWT stub that takes any token as the session's.
func mountLogoutServer(t *testing.T, s *session) http.Handler {
	t.Helper()
	validator.SetupValidator()
	jwtStub := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := models.WithIdentity(r.Context(), &models.Identity{
				Sub:  models.Subject{ID: s.actor.ID, ProjectID: nil, Email: s.actor.Email, Type: s.actor.Type},
				Cred: models.Credential{Type: models.TokenCredentialType},
			})
			// Like the real JWT authenticator: the bearer token rides
			// along for the operations that act on it.
			token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			ctx = models.WithAccessToken(ctx, token)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	return newTestRouter(t, serverFrom(operations{authn: authn.New(authn.Deps{DB: s.DB, Audit: s.Audit, Tokens: s.tokens, Tx: s.Tx})}), httpserver.Primitives{
		JWT:    jwtStub,
		APIKey: mwJWT,
		Any:    mwAnyAuth,
		Scopes: testScopeCheckers(),
	}, completedSetup())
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
	garbage := func(*models.UserTokensOutput) (string, string) { return "garbage", "" }
	tests := []struct {
		name        string
		tokens      func(pair *models.UserTokensOutput) (access, refresh string)
		wantCode    int
		wantEntries int
	}{
		{
			name:        "the access token alone is enough",
			tokens:      func(pair *models.UserTokensOutput) (string, string) { return pair.AccessToken, "" },
			wantCode:    http.StatusNoContent,
			wantEntries: 1,
		},
		{
			// The one entry ends the refresh token too: it carries the
			// access token's jti.
			name:        "logout blacklists the session's access token",
			tokens:      func(pair *models.UserTokensOutput) (string, string) { return pair.AccessToken, pair.RefreshToken },
			wantCode:    http.StatusNoContent,
			wantEntries: 1,
		},
		{
			name:     "invalid access token rejected",
			tokens:   garbage,
			wantCode: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSession(t)
			access, refresh := tt.tokens(s.pair)
			rec := doLogout(mountLogoutServer(t, s), access, refresh)
			if rec.Code != tt.wantCode {
				t.Fatalf("want %d, got %d %s", tt.wantCode, rec.Code, rec.Body.String())
			}
			if rec.Code == http.StatusNoContent && rec.Body.Len() != 0 {
				t.Fatalf("want no body, got %s", rec.Body.String())
			}
			if got := testseed.Read[int](s.World, `SELECT count(*) FROM blacklist_entries`); got != tt.wantEntries {
				t.Fatalf("want %d blacklist entries, got %d", tt.wantEntries, got)
			}
		})
	}
}
