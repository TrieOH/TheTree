// Package identityxtest is the suite of IdentityX's tests: what every backend's
// has, and the people, organizations and projects of this one.
package identityxtest

import (
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/client"
	"IdentityX/internal/app"
	"IdentityX/internal/testsetup"
	"IdentityX/models"
	"lib/testing/apitest"
	"lib/testing/pgtest"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/jobs"
	"github.com/TrieOH/ts/kit/testclient"
	"github.com/TrieOH/ts/kit/types"
)

// Suite is embedded in the suite of each feature.
type Suite struct {
	apitest.Suite

	Seed Seed
}

// Migrated is an empty database of IdentityX.
func (s *Suite) Migrated(tb testing.TB) *pgtest.Database {
	tb.Helper()
	return testsetup.Postgres(tb)
}

// Backend is the same app that main.go runs. A suite that needs other settings
// has a Backend of its own, which changes Config and gives it to App.
func (s *Suite) Backend() backend.App { return s.App(s.Config()) }

// App is the app with some settings.
func (s *Suite) App(cfg app.Config) backend.App {
	s.Seed = Seed{suite: s, legalRequired: cfg.LegalAcceptanceRequired}
	return app.New(cfg, jobs.OnQueue(s.Jobs))
}

// Config is the settings that most tests run with.
func (s *Suite) Config() app.Config {
	return app.Config{
		Postgres: s.DB.Config(), SMTP: s.Mail.Config(),
		AppName: "IdentityX", APIURL: "http://identityx.test", ClientIPHeader: "none", DisableRateLimit: true,
		AppURL: "https://idx.test", Issuer: "https://identityx.test", ContactEmail: "contact@idx.test",
		EncryptionKey: testsetup.EncryptionKey, HmacSecret: "test-hmac-secret-32-bytes-long!!",
		KeyLifetime: 168 * time.Hour, RotateKeysJobDuration: time.Hour,
		AccessTokenLifetime: time.Hour, RefreshTokenLifetime: 7 * 24 * time.Hour,
		EmailVerifyTokenTTL: time.Hour, EmailResetTokenTTL: time.Hour,
	}
}

// Person is somebody signed in: their requests are theirs.
type Person struct {
	*client.Client

	ID   uuid.UUID
	Name string

	suite   *Suite
	project *uuid.UUID // nil on the platform
}

// LogIn logs in with Password, as from another device. The person goes on with
// the session they had.
func (p *Person) LogIn() (models.UserTokensOutput, *testclient.Problem) {
	p.suite.Helper()
	body := models.IDXLoginInput{Email: types.Email(p.Name + "@example.com"), Password: Password}
	return p.suite.Nobody().PostLogin(body, client.PostLoginParams{ProjectID: p.project})
}

// SignedIn is whoever these tokens are of.
func (s *Suite) SignedIn(tokens models.UserTokensOutput) *client.Client {
	return client.New(s.As(tokens.AccessToken))
}

// Nobody isn't signed in.
func (s *Suite) Nobody() *client.Client { return client.New(s.Client) }
