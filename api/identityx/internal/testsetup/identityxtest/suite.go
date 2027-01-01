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
	"lib/testing/apitest"
	"lib/testing/pgtest"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/jobs"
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

// Backend is the same app that main.go runs.
func (s *Suite) Backend() backend.App {
	s.Seed = Seed{s}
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

	ID   uuid.UUID
	Name string
}

// Nobody isn't signed in.
func (s *Suite) Nobody() *client.Client { return client.New(s.Client) }
