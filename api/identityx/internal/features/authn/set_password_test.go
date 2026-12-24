package authn

import (
	"context"
	"errors"
	"testing"

	"IdentityX/errs"
	"IdentityX/internal/testseed"
	"IdentityX/models"
	"lib/crypto"
)

// flagged is signed in as actor with a token minted while it had no
// password.
func flagged(actor *models.Actor) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub:                   models.Subject{ID: actor.ID, Type: models.HumanActorType},
		Cred:                  models.Credential{Type: models.TokenCredentialType},
		PasswordSetupRequired: true,
	})
}

func (f *fixture) setPassword(ctx context.Context) error {
	_, err := f.ops.PostSetPassword(ctx, testseed.Caller(ctx), models.SetPasswordInput{Password: testPassword})
	return err
}

func TestSetPasswordRefusesAnAccountWithAPassword(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("actor@trieoh.com", testseed.WithHash("existing"))

	err := f.setPassword(flagged(actor))
	if !errors.Is(err, errs.ErrPasswordAlreadySet) {
		t.Fatalf("want password-already-set, got %v", err)
	}
	if hash := *f.Reload(actor).PasswordHash; hash != "existing" {
		t.Fatalf("the password changed to %s", hash)
	}
}

// Concurrent set-password calls can all see no password; the conditional
// update lets only one through.
func TestSetPasswordLosesTheRaceToAConcurrentSet(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("actor@trieoh.com")
	const n = 4
	results := make(chan error, n)
	for range n {
		go func() { results <- f.setPassword(flagged(actor)) }()
	}
	set := 0
	for range n {
		err := <-results
		switch {
		case err == nil:
			set++
		case !errors.Is(err, errs.ErrPasswordAlreadySet):
			t.Errorf("want password-already-set, got %v", err)
		}
	}
	if set != 1 {
		t.Fatalf("%d calls set the password, want 1", set)
	}
	if crypto.Verify(testPassword, *f.Reload(actor).PasswordHash) != nil {
		t.Fatal("the stored hash isn't of the password")
	}
}

func TestSetPasswordIsHumanOnly(t *testing.T) {
	err := newFixture(t).setPassword(notHuman(models.ServiceActorType))
	if !errors.Is(err, errs.ErrHumanOnly) {
		t.Fatalf("want human-only, got %v", err)
	}
}

// Introspect reads has_password from the token, and re-reads the actor
// only for a token flagged as needing a password.
func TestIntrospectHasPassword(t *testing.T) {
	broken := on(t, testseed.Broken(t, errors.New("asked the database")))
	plain := testseed.As(&models.Actor{Type: models.HumanActorType, PasswordHash: new("any")})
	got, err := broken.ops.GetIntrospect(plain, testseed.Caller(plain))
	if err != nil || !got.HasPassword {
		t.Fatalf("want has_password from the token, got %+v %v", got, err)
	}

	f := newFixture(t)
	ctx := flagged(f.Actor("actor@trieoh.com", testseed.WithHash("set-since")))
	got, err = f.ops.GetIntrospect(ctx, testseed.Caller(ctx))
	if err != nil || !got.HasPassword {
		t.Fatalf("a flagged token must reflect a password set since, got %+v %v", got, err)
	}
}
