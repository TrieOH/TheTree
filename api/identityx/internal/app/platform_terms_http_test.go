package app

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"IdentityX/internal/sqlc"

	"github.com/TrieOH/ts/kit/database"
)

// Startup syncs the embedded profile schemas but publishes no platform terms,
// so platform sign-up and OAuth keep working without accepted_tos. Once terms
// exist, both flows ask for it.
func TestPlatformSignUpWithoutPublishedTermsRealDB(t *testing.T) {
	ctx := context.Background()
	f := newUnifiedFixture(t)
	_, err := loadStartup(ctx, f.Pool, time.Now())
	mustNoErrApp(t, "startup", err)

	_, err = f.DB.GetCurrentTos(ctx, nil)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("startup must not publish platform terms, got err=%v", err)
	}

	f.register(t, "no-terms@example.com", "S3curePassw0rd!", nil)
	f.provider.as("no-terms-google", "no-terms-google@example.com")
	decodeTokens(t, f.oauthSignIn(t, nil), http.StatusCreated)

	mustNoErrApp(t, "publish platform terms", f.tosOps.SyncPlatformTosWith(ctx, "Platform terms v1"))

	rec := f.do(t, http.MethodPost, "/auth/register", "", `{"email":"terms@example.com","password":"S3curePassw0rd!"}`)
	wantProblem(t, rec, http.StatusBadRequest, "accept the terms of service")
	rec = f.do(t, http.MethodGet, "/auth/google/connect", "", "")
	wantProblem(t, rec, http.StatusBadRequest, "accept the terms of service")

	rec = f.do(t, http.MethodPost, "/auth/register", "", `{"email":"terms@example.com","password":"S3curePassw0rd!","accepted_tos":true}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register with accepted_tos: %d %s", rec.Code, rec.Body.String())
	}
	version, err := f.DB.GetLatestAcceptedTosVersion(ctx, sqlc.GetLatestAcceptedTosVersionParams{ActorID: f.actorByEmail(t, "terms@example.com", nil).ID})
	if err != nil || version != 1 {
		t.Fatalf("sign-up must record the platform acceptance, got version %d err=%v", version, err)
	}
}
