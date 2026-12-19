package authn

import (
	"context"
	"testing"
	"uuid"

	"IdentityX/ports"
	"lib/crypto"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

func TestRehashMovesAnOldHashToTheCurrentParams(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := testActor()
	old, err := crypto.Hash("Passw0rd!", crypto.Params{Memory: 64 * 1024, Iterations: 3, Parallelism: 2, SaltLength: 16, KeyLength: 32})
	if err != nil {
		t.Fatal(err)
	}
	actor.PasswordHash = &old
	actors := mock.Mock[ports.ActorRepo](ctrl)
	captor := mock.Captor[string]()
	_ = mock.When(actors.UpdatePasswordHash(mock.AnyContext(), mock.Equal(actor.ID), captor.Capture())).ThenReturn(nil)

	emailOps(t, ctrl, actors, actionMgr(mock.Mock[ports.ActionTokenRepo](ctrl))).rehash(context.Background(), &actor, "Passw0rd!")

	hashes := captor.Values()
	if len(hashes) != 1 {
		t.Fatalf("UpdatePasswordHash called %d times, want 1", len(hashes))
	}
	if crypto.NeedsRehash(hashes[0], crypto.Default) || crypto.Verify("Passw0rd!", hashes[0]) != nil {
		t.Fatalf("stored hash isn't a current-params hash of the password: %s", hashes[0])
	}
}

func TestRehashLeavesACurrentHashAlone(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := testActor()
	current, err := crypto.Hash("Passw0rd!", crypto.Default)
	if err != nil {
		t.Fatal(err)
	}
	actor.PasswordHash = &current
	actors := mock.Mock[ports.ActorRepo](ctrl)

	emailOps(t, ctrl, actors, actionMgr(mock.Mock[ports.ActionTokenRepo](ctrl))).rehash(context.Background(), &actor, "Passw0rd!")

	_ = mock.Verify(actors, mock.Never()).UpdatePasswordHash(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[string]())
}
