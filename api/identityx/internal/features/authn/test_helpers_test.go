package authn

import (
	"context"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/sessions"
	"IdentityX/internal/testsetup"
	"IdentityX/models"
	"lib/crypto"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

const testPassword = "S3curePassw0rd!"

// fixture is the operations wired as in production, over a database where
// the platform has a key to sign with. Only the emails are a mock.
type fixture struct {
	*testsetup.World

	ops    *Operations
	action *sessions.ActionTokenManager
	sender EmailSender
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	w := testsetup.New(t)
	w.SigningKey(nil)
	return on(t, w)
}

func on(t *testing.T, w *testsetup.World) *fixture {
	t.Helper()
	f := &fixture{
		World:  w,
		action: sessions.NewActionTokenManager(w.DB, []byte("test-hmac-secret"), sessions.ActionTokenConfig{VerifyTTL: 10 * time.Minute, ResetTTL: 10 * time.Minute}),
		sender: mock.Mock[EmailSender](mock.NewMockController(t)),
	}
	f.ops = New(Deps{
		DB: w.DB, ActionTokens: f.action, EmailSender: f.sender,
		Tokens: sessions.NewManager(w.DB, sessions.Config{AccessTTL: time.Hour, RefreshTTL: 7 * 24 * time.Hour, Vault: testsetup.Vault}),
		Legal:  legal_documents.New(legal_documents.Deps{DB: w.DB, Authz: w.Authz, Hasher: testsetup.Hasher}),
	})
	return f
}

// hashOf hashes password, which takes a while on purpose.
func hashOf(t *testing.T, password string) string {
	t.Helper()
	hash, err := crypto.Hash(password, crypto.Default)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	return hash
}

// signsInWith gives an actor testPassword.
func signsInWith(t *testing.T, password string) func(*db.RegisterActorParams) {
	t.Helper()
	return testsetup.WithHash(hashOf(t, password))
}

// mint is a fresh action token of actor's.
func (f *fixture) mint(t *testing.T, actor *models.Actor, purpose models.ActionTokenPurpose) string {
	t.Helper()
	token, _, err := f.action.Mint(context.Background(), purpose, actor.ID, nil)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	return token
}

// sessionsEnded is why all of actor's sessions were ended, nil when they
// weren't.
func (f *fixture) sessionsEnded(t *testing.T, actor *models.Actor) *string {
	t.Helper()
	return testsetup.Read[*string](f.World, `SELECT max(coalesce(reason, '')) FROM blacklist_entries
		WHERE target = $1 AND type = 'actor' AND (expires_at IS NULL OR expires_at > now())`, actor.ID.String())
}
