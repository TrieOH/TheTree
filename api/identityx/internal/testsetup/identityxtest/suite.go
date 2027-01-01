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
	"github.com/TrieOH/ts/kit/types"
)

const password = "S3curePassw0rd!"

// Suite is embedded in the suite of each feature.
type Suite struct{ apitest.Suite }

// Migrated is an empty database of IdentityX.
func (s *Suite) Migrated(tb testing.TB) *pgtest.Database {
	tb.Helper()
	return testsetup.Postgres(tb)
}

// Backend is the same app that main.go runs.
func (s *Suite) Backend() backend.App {
	return app.New(app.Config{
		Postgres: s.DB.Config(), SMTP: s.Mail.Config(),
		AppName: "IdentityX", APIURL: "http://identityx.test", ClientIPHeader: "none", DisableRateLimit: true,
		AppURL: "https://idx.test", Issuer: "https://identityx.test", ContactEmail: "contact@idx.test",
		EncryptionKey: testsetup.EncryptionKey, HmacSecret: "test-hmac-secret-32-bytes-long!!",
		KeyLifetime: 168 * time.Hour, RotateKeysJobDuration: time.Hour,
		AccessTokenLifetime: time.Hour, RefreshTokenLifetime: 7 * 24 * time.Hour,
		EmailVerifyTokenTTL: time.Hour, EmailResetTokenTTL: time.Hour,
	}, jobs.OnQueue(s.Jobs))
}

// Person is somebody signed in: their requests are theirs.
type Person struct {
	*client.Client

	ID uuid.UUID
}

// Nobody isn't signed in.
func (s *Suite) Nobody() *client.Client { return client.New(s.Client) }

// Admin sets the platform up, so it has to be the first account.
func (s *Suite) Admin(email string) *Person {
	s.Helper()
	body := models.IDXLoginInput{Email: types.Email(email), Password: password}
	_, problem := s.Nobody().PostSetup(body)
	s.NoProblem(problem)
	return s.ClientAs(email)
}

// Person signs somebody up.
func (s *Suite) Person(email string) *Person {
	s.Helper()
	body := models.IDXRegisterInput{Email: types.Email(email), Password: password}
	problem := s.Nobody().PostRegister(body)
	s.NoProblem(problem)
	return s.ClientAs(email)
}

// ClientAs signs in somebody who already has an account.
func (s *Suite) ClientAs(email string) *Person {
	s.Helper()
	body := models.IDXLoginInput{Email: types.Email(email), Password: password}
	tokens, problem := s.Nobody().PostLogin(body)
	s.NoProblem(problem)

	signedIn := client.New(s.As(tokens.AccessToken))
	identity, problem := signedIn.GetIntrospect()
	s.NoProblem(problem)
	return &Person{Client: signedIn, ID: identity.Sub.ID}
}

// Org makes an organization of somebody's.
func (s *Suite) Org(owner *Person, slug string) models.Organization {
	s.Helper()
	body := models.CreateOrganizationInput{Name: slug, Slug: models.Handle(slug)}
	org, problem := owner.CreateOrganization(body)
	s.NoProblem(problem)
	return org
}
