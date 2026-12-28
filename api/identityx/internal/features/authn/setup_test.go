package authn

import (
	"context"
	"errors"
	"testing"

	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup"
)

// Two first setups can both pass the handler's check. The one that takes
// the lock second must find the first account and create nothing.
func TestSetupRefusesWhenAnActorAppearedUnderTheLock(t *testing.T) {
	f := newFixture(t)
	f.Actor("first@trieoh.com")

	err := f.ops.createSuperAdmin(context.Background(), "admin@trieoh.com", testPassword)
	if !errors.Is(err, errs.ErrSetupComplete) {
		t.Fatalf("want setup complete, got %v", err)
	}
	if n := testsetup.Read[int](f.World, `SELECT count(*) FROM actors`); n != 1 {
		t.Fatalf("there are %d actors, want only the first", n)
	}
}

// Of first setups sent at once, one creates the platform's admin.
func TestConcurrentSetupsCreateOneAdmin(t *testing.T) {
	f := newFixture(t)
	const n = 4
	results := make(chan error, n)
	for range n {
		go func() { results <- f.ops.createSuperAdmin(context.Background(), "admin@trieoh.com", testPassword) }()
	}
	created := 0
	for range n {
		err := <-results
		switch {
		case err == nil:
			created++
		case !errors.Is(err, errs.ErrSetupComplete):
			t.Errorf("want setup complete, got %v", err)
		}
	}
	if created != 1 {
		t.Fatalf("%d setups created an admin, want 1", created)
	}
}
