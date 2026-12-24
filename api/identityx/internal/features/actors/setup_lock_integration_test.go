package actors_test

import (
	"context"
	"testing"

	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"
)

func TestSetupLockAndHasAnyRealDB(t *testing.T) {
	w := testseed.New(t)
	ctx := context.Background()

	err := w.DB.LockSetup(ctx)
	if err != nil {
		t.Fatalf("LockSetup: %v", err)
	}
	exists, err := w.DB.HasAnyActor(ctx)
	if err != nil || exists {
		t.Fatalf("HasAny on an empty database: %v, %v; want false", exists, err)
	}

	email := new("first@trieoh.com")
	_, err = w.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
		AuthMethod:   models.PasswordAuthMethod,
		PasswordHash: new("x"),
		Email:        email,
		Type:         models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	exists, err = w.DB.HasAnyActor(ctx)
	if err != nil || !exists {
		t.Fatalf("HasAny after the first actor: %v, %v; want true", exists, err)
	}
}
