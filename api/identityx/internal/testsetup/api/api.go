// Package api is for tests only: IdentityX as it runs in production, over a
// test's database, with a fake Google and GitHub to sign in with. Its tests are
// in the external test package of the feature they are about, because it
// imports every feature.
package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"IdentityX/internal/app"
	"IdentityX/internal/testsetup"
	"IdentityX/models"
	"lib/testing/apitest"
	"lib/testing/mailtest"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/jobs"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/go-chi/chi/v5"
)

// API is a running IdentityX.
type API struct {
	*testsetup.World
	*app.Features

	Handler  http.Handler
	Provider *FakeProvider
	// App is a project with its own Google login.
	App *models.Project
	// Now is the clock of the verification.
	Now func() time.Time
}

// New starts IdentityX over an empty database.
func New(t *testing.T) *API {
	t.Helper()
	ctx := context.Background()
	f := &API{World: testsetup.New(t), Provider: NewFakeProvider(t), Now: time.Now}
	cfg := app.Config{
		Postgres: f.Database.Config(), SMTP: mailtest.Start(t).Inbox(t).Config(),
		AppName: "IdentityX", APIURL: "http://identityx.test", ClientIPHeader: "none", DisableRateLimit: true,
		AppURL: "https://idx.test", Issuer: "https://identityx.test", ContactEmail: "contact@idx.test",
		EncryptionKey: testsetup.EncryptionKey, HmacSecret: "test-hmac-secret-32-bytes-long!!",
		KeyLifetime: 168 * time.Hour, RotateKeysJobDuration: time.Hour,
		AccessTokenLifetime: time.Hour, RefreshTokenLifetime: 7 * 24 * time.Hour,
		EmailVerifyTokenTTL: time.Hour, EmailResetTokenTTL: time.Hour,
		GoogleClientID: "plat-google", GoogleClientSecret: "s", GithubClientID: "plat-github", GithubClientSecret: "s",
	}
	idx := app.New(cfg, jobs.OnQueue(f.Jobs))
	// What app.Build does, but it keeps the features.
	idx.Build = func(ctx context.Context, d *backend.Deps, r chi.Router) (err error) {
		f.Features, err = app.Start(ctx, cfg, d, r)
		return err
	}
	f.Handler = apitest.Open(t, idx).Handler
	f.Authn.DisableLoginLimit = false // only the limit per address is off
	f.OAuthProviders.Meta = f.Provider.Meta()
	f.Verification.Now = func() time.Time { return f.Now() }

	// A test publishes the documents it needs.
	f.Exec(`TRUNCATE legal_documents CASCADE`)
	f.App = f.seedProject(t)
	Must(t, "keys of the project", f.Keys.Rotate(ctx))
	f.Jobs.Take()
	return f
}

// RunJob runs one of the jobs, by name.
func (f *API) RunJob(t *testing.T, name string) {
	t.Helper()
	if got := f.Jobs.Run(t, name, nil); got != libjobs.Done {
		t.Fatalf("%s: %s", name, got)
	}
}

// Token signs somebody in, without asking for a password.
func (f *API) Token(t *testing.T, actor *models.Actor) string {
	t.Helper()
	Must(t, "keys of its project", f.Keys.Rotate(t.Context()))
	pair, err := f.Sessions.Tokens.Mint(t.Context(), actor)
	Must(t, "sign in", err)
	return pair.AccessToken
}

// APIKeyOf is a key of a service, made by its project's owner.
func (f *API) APIKeyOf(t *testing.T, service *models.Actor) string {
	t.Helper()
	project, err := f.DB.GetProjectByID(t.Context(), *service.ProjectID)
	Must(t, "project", err)
	owner, err := f.DB.GetActorByID(t.Context(), project.OwnerID)
	Must(t, "owner", err)
	ctx := testsetup.As(owner)
	key, err := f.APIKeys.CreateAPIKey(ctx, testsetup.Caller(ctx), service.ID, new("server"), nil, nil, project.ID)
	Must(t, "key", err)
	return key.RawKey
}
