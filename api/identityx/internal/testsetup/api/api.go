// Package api is for tests only: IdentityX as app.Start puts it together, over a
// test's database, with a fake Google and GitHub to sign in with. Its tests are
// in the external test package of the feature they are about, because it
// imports every feature.
package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	spec "IdentityX"
	"IdentityX/gen/problems"
	"IdentityX/internal/app"
	"IdentityX/internal/testsetup"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/backend"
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
		AppName: "IdentityX", APIURL: "http://identityx.test", ClientIPHeader: "none", DisableRateLimit: true,
		AppURL: "https://idx.test", Issuer: "https://identityx.test", ContactEmail: "contact@idx.test",
		EncryptionKey: testsetup.EncryptionKey, HmacSecret: "test-hmac-secret-32-bytes-long!!",
		KeyLifetime: 168 * time.Hour, RotateKeysJobDuration: time.Hour,
		AccessTokenLifetime: time.Hour, RefreshTokenLifetime: 7 * 24 * time.Hour,
		EmailVerifyTokenTTL: time.Hour, EmailResetTokenTTL: time.Hour,
		GoogleClientID: "plat-google", GoogleClientSecret: "s", GithubClientID: "plat-github", GithubClientSecret: "s",
	}
	handler, closeAll, err := backend.Open(ctx, backend.App{
		Name: cfg.AppName, Spec: spec.OpenAPISpec, Operations: problems.Operations, Server: cfg.Server,
		Errors: problems.Mapper(app.Problem), Problems: problems.Docs,
		Modules: []backend.Module{{Name: "test", Open: func(_ context.Context, d *backend.Deps) (backend.Close, error) {
			d.DB, d.Jobs = f.Pool, f.Jobs
			return backend.NoClose, nil
		}}},
		Build: func(ctx context.Context, d *backend.Deps, r chi.Router) (err error) {
			f.Features, err = app.Start(ctx, cfg, d, r)
			return err
		},
	})
	Must(t, "start", err)
	t.Cleanup(func() { Must(t, "close", closeAll(context.Background())) })
	f.Handler = handler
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
func (f *API) RunJob(t *testing.T, name string) error {
	t.Helper()
	return f.Jobs.Run(name, nil)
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
