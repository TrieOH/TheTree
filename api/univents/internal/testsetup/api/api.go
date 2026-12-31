// Package api is for tests only: Univents as it runs in production, over a
// test's database, with a fake IdentityX and a fake Payssage. Its tests are in
// the external test package of the feature they are about, because it imports
// every feature.
package api

import (
	"strings"
	"testing"
	"uuid"

	"lib/testing/apitest"
	"lib/testing/mailtest"
	"lib/testing/pgtest"
	"univents/internal/app"
	"univents/internal/testsetup"

	"github.com/TrieOH/TheTree/sdk/go/IdentityX/idxtest"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/backend/jobs"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

// API is a running Univents. Its requests aren't signed in: a Person's are.
type API struct {
	*apitest.Client

	T         *testing.T
	IdentityX *idxtest.IdentityX
	Payssage  *Payssage
	Database  *pgtest.Database
	Jobs      *jobstest.Queue
	Mail      *mailtest.Inbox
}

type (
	Object = apitest.Object
	Answer = apitest.Answer
)

// New starts Univents over an empty database.
func New(t *testing.T, settings ...func(*app.Config)) *API {
	t.Helper()
	f := &API{
		T: t, IdentityX: idxtest.New(t), Payssage: newPayssage(t), Database: testsetup.Postgres(t),
		Jobs: jobstest.New(), Mail: mailtest.Start(t).Inbox(t),
	}
	login := f.IdentityX.Config()
	cfg := app.Config{
		IdentityX: identityx.Config{URL: login.BaseURL, APIKey: login.APIKey, ProjectID: login.ProjectID},
		Postgres:  f.Database.Config(), SMTP: f.Mail.Config(),
		AppURL: testsetup.AppURL, HmacSecret: testsetup.HmacSecret,
		PayssageURL: f.Payssage.URL, PayssageAPIKey: payssageKey, PayssageWalletID: f.Payssage.Wallet, PayssageVerifyWalletOnBoot: true,
	}
	cfg.AppName, cfg.APIURL, cfg.ClientIPHeader, cfg.DisableRateLimit, cfg.DebugMode = "univents", "http://univents.test", "none", true, true
	for _, set := range settings {
		set(&cfg)
	}
	f.Client = apitest.Open(t, app.New(cfg, jobs.OnQueue(f.Jobs))).Client
	return f
}

// Person is somebody with an account.
type Person struct {
	*idxtest.Person

	api *API
}

// Person makes somebody new, with a verified address.
func (f *API) Person() *Person { return &Person{f.IdentityX.Person(), f} }

// PersonAt is Person with an address.
func (f *API) PersonAt(email string) *Person { return &Person{f.IdentityX.PersonAt(email), f} }

// Call sends a request of theirs.
func (p *Person) Call(method, path string, body any) Answer {
	p.api.T.Helper()
	return p.api.As(p.Token()).Call(method, path, body)
}

// RunJob runs one of the jobs, by name. arg is nil for one that takes nothing.
func (f *API) RunJob(name string, arg any) {
	f.T.Helper()
	if got := f.Jobs.Run(f.T, name, arg); got != libjobs.Done {
		f.T.Fatalf("%s: %s", name, got)
	}
}

// slug is one nobody has.
func slug(of string) string { return of + "-" + strings.ToLower(uuid.New().String()[:8]) }
