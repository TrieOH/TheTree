package authn

import (
	"context"
	"testing"

	"IdentityX/internal/testseed"
	"lib/crypto"
)

func TestRehashMovesAnOldHashToTheCurrentParams(t *testing.T) {
	f := newFixture(t)
	old, err := crypto.Hash(testPassword, crypto.Params{Memory: 64 * 1024, Iterations: 3, Parallelism: 2, SaltLength: 16, KeyLength: 32})
	if err != nil {
		t.Fatal(err)
	}
	actor := f.Actor("actor@trieoh.com", testseed.WithHash(old))

	f.ops.rehash(context.Background(), actor, testPassword)

	stored := *f.Reload(actor).PasswordHash
	if crypto.NeedsRehash(stored, crypto.Default) || crypto.Verify(testPassword, stored) != nil {
		t.Fatalf("stored hash isn't a current-params hash of the password: %s", stored)
	}
}

func TestRehashLeavesACurrentHashAlone(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("actor@trieoh.com", signsInWith(t, testPassword))

	f.ops.rehash(context.Background(), actor, testPassword)

	if stored := *f.Reload(actor).PasswordHash; stored != *actor.PasswordHash {
		t.Fatalf("the hash changed from %s to %s", *actor.PasswordHash, stored)
	}
}
