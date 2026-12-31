// Package api is for tests only: IdentityX as it runs in production, over a
// test's database, with a fake Google and GitHub to sign in with,
// and a fake DNS. Its tests are
// in the external test package of the feature they are about, because it
// imports every feature.
package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/internal/app"
	"IdentityX/internal/testsetup"
	"IdentityX/models"
	"lib/testing/apitest"
	"lib/testing/mailtest"
	"lib/testing/pgtest"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/jobs"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// API is a running IdentityX. Its requests aren't signed in: As is, and a
// Person's are.
type API struct {
	*apitest.Client
	*app.Features // for what no setting or request can do, like moving a clock

	T        *testing.T
	Handler  http.Handler
	Database *pgtest.Database
	Pool     *pgxpool.Pool // the Database's
	// DB is for what a request can't do, like something that happened a month ago.
	DB       *db.DB
	Jobs     *jobstest.Queue
	Mail     *mailtest.Inbox
	Provider *FakeProvider
	DNS      *FakeDNS
	// App is a project with its own Google login.
	App *models.Project
	// Now is the clock of the verification.
	Now func() time.Time
}

// New starts IdentityX over an empty database.
func New(t *testing.T) *API {
	t.Helper()
	ctx, database := context.Background(), testsetup.Postgres(t)
	f := &API{
		T: t, Database: database, Pool: database.Pool, DB: db.NewDB(database.Pool), Jobs: jobstest.New(), Mail: mailtest.Start(t).Inbox(t),
		Provider: NewFakeProvider(t), DNS: newFakeDNS(t), Now: time.Now,
	}
	cfg := app.Config{
		Postgres: f.Database.Config(), SMTP: f.Mail.Config(),
		AppName: "IdentityX", APIURL: "http://identityx.test", ClientIPHeader: "none", DisableRateLimit: true,
		AppURL: "https://idx.test", Issuer: "https://identityx.test", ContactEmail: "contact@idx.test",
		EncryptionKey: testsetup.EncryptionKey, HmacSecret: "test-hmac-secret-32-bytes-long!!",
		KeyLifetime: 168 * time.Hour, RotateKeysJobDuration: time.Hour,
		AccessTokenLifetime: time.Hour, RefreshTokenLifetime: 7 * 24 * time.Hour,
		EmailVerifyTokenTTL: time.Hour, EmailResetTokenTTL: time.Hour,
		DomainDoHURL:   f.DNS.url,
		GoogleClientID: "plat-google", GoogleClientSecret: "s", GithubClientID: "plat-github", GithubClientSecret: "s",
	}
	idx := app.New(cfg, jobs.OnQueue(f.Jobs))
	// What app.Build does, but it keeps the features.
	idx.Build = func(ctx context.Context, d *backend.Deps, r chi.Router) (err error) {
		f.Features, err = app.Start(ctx, cfg, d, r)
		return err
	}
	running := apitest.Open(t, idx)
	f.Client, f.Handler = running.Client, running.Handler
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
