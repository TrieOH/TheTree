package app

import (
	"context"
	"testing"
	"time"

	"IdentityX/internal/testseed"
	"IdentityX/internal/tokens"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
)

// session is a person signed in, and what the JWT authenticator checks their
// token against.
type session struct {
	*testseed.World

	tokens *tokens.Manager
	auths  httpserver.Authenticators
	actor  *models.Actor
	pair   *models.UserTokensOutput
}

func newSession(t *testing.T) *session {
	t.Helper()
	w := testseed.New(t)
	w.SigningKey(nil)
	s := &session{World: w, actor: w.Actor("actor@trieoh.com", testseed.WithHash("hash"))}
	s.tokens = tokens.NewManager(w.DB, tokens.Config{AccessTTL: 15 * time.Minute, RefreshTTL: 24 * time.Hour, Vault: testseed.Vault}, tokens.WithTx(w.Tx))
	s.auths = authenticators(s.tokens, nil)
	pair, err := s.tokens.Mint(context.Background(), s.actor)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	s.pair = pair
	return s
}
