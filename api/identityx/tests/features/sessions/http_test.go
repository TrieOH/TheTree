package sessions_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/db"
	"IdentityX/internal/features/sessions"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/pgtest"

	"github.com/TrieOH/ts/kit/cache"
)

func TestATokenThatIsNotOurs(t *testing.T) {
	f := api.New(t)
	ana := f.Person("ana@example.com")
	ana.Call(http.MethodGet, "/auth/introspect", nil).Is(http.StatusOK)
	f.As(ana.Token[:len(ana.Token)-2]+"xx").Call(http.MethodGet, "/auth/introspect", nil).Problem(http.StatusUnauthorized, "invalid-token")
}

// While the signing key is cached, it isn't read again.
func TestTheSigningKeyIsCached(t *testing.T) {
	f := api.New(t)
	ana := f.Person("ana@example.com")
	ana.Call(http.MethodGet, "/auth/introspect", nil).Is(http.StatusOK)

	f.Exec(`UPDATE crypto_keys SET status = 'revoked' WHERE project_id IS NULL`)
	ana.Call(http.MethodGet, "/auth/introspect", nil).Is(http.StatusOK)
	cache.Forget(t.Context(), cachetags.SigningKeys)
	ana.Call(http.MethodGet, "/auth/introspect", nil).Problem(http.StatusUnauthorized, "signing-key-revoked")
}

// Whoever signed up with a provider has no password. Once they set one, the
// token of their other device says so too.
func TestIntrospectSaysWhetherThereIsAPassword(t *testing.T) {
	f := api.New(t)
	f.Provider.As("ana-google", "ana@example.com")
	phone := f.As(api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated).AccessToken)
	ana := f.As(api.DecodeTokens(t, f.OauthSignIn(t, nil), http.StatusCreated).AccessToken)
	if phone.Call(http.MethodGet, "/auth/introspect", nil).Read[models.Identity](http.StatusOK).HasPassword {
		t.Error("she has a password before she set one")
	}
	ana.Call(http.MethodPost, "/auth/set-password", api.Object{"password": api.Password}).Is(http.StatusOK)
	if !phone.Call(http.MethodGet, "/auth/introspect", nil).Read[models.Identity](http.StatusOK).HasPassword {
		t.Error("she has no password after she set one")
	}
}

// For everybody else it comes from the token.
func TestIntrospectAsksTheDatabaseNothing(t *testing.T) {
	ops := sessions.New(sessions.Deps{DB: db.NewDB(pgtest.Broken(t, errors.New("asked the database")))})
	got, err := ops.GetIntrospect(context.Background(), &models.Identity{
		Sub: models.Subject{Type: models.HumanActorType}, Cred: models.Credential{Type: models.TokenCredentialType}, HasPassword: true,
	})
	if err != nil || !got.HasPassword {
		t.Fatalf("got %+v, %v", got, err)
	}
}
