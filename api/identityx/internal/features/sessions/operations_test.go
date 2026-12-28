package sessions

import (
	"errors"
	"testing"

	"IdentityX/internal/testsetup"
	"IdentityX/models"
)

// Introspect reads has_password from the token, and re-reads the actor
// only for a token flagged as needing a password.
func TestIntrospectHasPassword(t *testing.T) {
	broken := New(Deps{DB: testsetup.Broken(t, errors.New("asked the database")).DB})
	plain := testsetup.As(&models.Actor{Type: models.HumanActorType, PasswordHash: new("any")})
	got, err := broken.GetIntrospect(plain, testsetup.Caller(plain))
	if err != nil || !got.HasPassword {
		t.Fatalf("want has_password from the token, got %+v %v", got, err)
	}

	w := testsetup.New(t)
	actor := w.Actor("actor@trieoh.com", testsetup.WithHash("set-since"))
	flagged := testsetup.Caller(testsetup.As(actor))
	flagged.HasPassword, flagged.PasswordSetupRequired = false, true
	ctx := models.WithIdentity(t.Context(), flagged)
	got, err = New(Deps{DB: w.DB}).GetIntrospect(ctx, testsetup.Caller(ctx))
	if err != nil || !got.HasPassword {
		t.Fatalf("a flagged token must reflect a password set since, got %+v %v", got, err)
	}
}
