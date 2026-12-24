package authn

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/features/tos"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

const testPassword = "S3curePassw0rd!"

// fixture is the operations wired as in production, over a database where
// the platform has a key to sign with. Only the emails are a mock.
type fixture struct {
	*testseed.World

	ops    *Operations
	action *tokens.ActionTokenManager
	sender EmailSender
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	w := testseed.New(t)
	w.SigningKey(nil)
	return on(t, w)
}

func on(t *testing.T, w *testseed.World) *fixture {
	t.Helper()
	f := &fixture{
		World:  w,
		action: tokens.NewActionTokenManager(w.DB, []byte("test-hmac-secret"), tokens.ActionTokenConfig{VerifyTTL: 10 * time.Minute, ResetTTL: 10 * time.Minute}),
		sender: mock.Mock[EmailSender](mock.NewMockController(t)),
	}
	f.ops = New(Deps{
		DB: w.DB, Tx: w.Tx, ActionTokens: f.action, EmailSender: f.sender,
		Tokens: tokens.NewManager(w.DB, tokens.Config{AccessTTL: time.Hour, RefreshTTL: 7 * 24 * time.Hour, Vault: testseed.Vault}, tokens.WithTx(w.Tx)),
		Tos:    tos.New(tos.Deps{DB: w.DB, Authz: w.Authz}),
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
func signsInWith(t *testing.T, password string) func(*sqlc.RegisterActorParams) {
	t.Helper()
	return testseed.WithHash(hashOf(t, password))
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
	entry, err := f.DB.GetBlacklistEntryByTargetAndType(context.Background(), sqlc.GetBlacklistEntryByTargetAndTypeParams{
		Target: actor.ID.String(), Type: models.BlacklistEntryTypeActor,
	})
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	if err != nil {
		t.Fatalf("read blacklist: %v", err)
	}
	return entry.Reason
}

// notHuman is signed in as something that isn't a person.
func notHuman(typ models.ActorType) context.Context {
	return testseed.As(&models.Actor{ID: uuid.New(), Type: typ})
}
