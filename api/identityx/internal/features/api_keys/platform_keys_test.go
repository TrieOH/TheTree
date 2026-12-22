package api_keys_test

import (
	"context"
	"errors"
	"testing"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/platform_roles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
)

func TestPlatformKeys(t *testing.T) {
	pool := testdb.Postgres(t, "../../../db/migrations")
	q := sqlc.New(pool)
	actorsRepo, projectsRepo, rolesRepo, keysRepo := actors.NewRepo(q), projects.NewRepo(q), platform_roles.NewRepo(q), api_keys.NewRepo(q)
	ops := api_keys.New(api_keys.Deps{
		HmacSecret: []byte("test-hmac-secret"), Actors: actorsRepo, APIKeys: keysRepo, Projects: projectsRepo,
		Authz: authz.New(organizations.NewRepo(q), projectsRepo, rolesRepo), Tx: database.NewPGXTxRunner(pool),
	})
	as := func(email string, role models.PlatformRole) context.Context {
		actor, err := actorsRepo.Register(t.Context(), models.Actor{Email: &email, AuthMethod: models.PasswordAuthMethod, Type: models.HumanActorType})
		if err != nil {
			t.Fatal(err)
		}
		if role != "" {
			_, err = rolesRepo.Give(t.Context(), actor.ID, role, nil)
			if err != nil {
				t.Fatal(err)
			}
		}
		return models.WithIdentity(t.Context(), &models.Identity{Sub: models.Subject{ID: actor.ID, Type: actor.Type}})
	}
	admin, developer := as("admin@trieoh.com", models.PlatformRoleSuperAdmin), as("dev@customer.com", "")

	first, err := ops.CreatePlatformAPIKey(admin, "website", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ops.CreatePlatformAPIKey(admin, "another", nil)
	if err != nil {
		t.Fatalf("a second key: %v", err)
	}
	scope, ok := ops.KeyProject(t.Context(), first.RawKey)
	if !ok || scope != models.PlatformKeyScope {
		t.Errorf("KeyProject = %q, %v", scope, ok)
	}

	ident, err := ops.Authenticate(t.Context(), first.RawKey)
	if err != nil {
		t.Fatal(err)
	}
	asKey := models.WithIdentity(t.Context(), ident)
	for name, ctx := range map[string]context.Context{"a developer": developer, "a platform key": asKey} {
		_, createErr := ops.CreatePlatformAPIKey(ctx, "x", nil)
		_, listErr := ops.ListPlatformAPIKeys(ctx)
		revokeErr := ops.RevokePlatformAPIKey(ctx, first.Key.ID)
		for _, err := range []error{createErr, listErr, revokeErr} {
			if !errors.Is(err, libauthz.ErrInsufficientRole) {
				t.Errorf("%s: %v, want insufficient role", name, err)
			}
		}
	}

	// A key that isn't the platform's is neither listed nor revoked here.
	person, err := models.RequireIdentity(developer)
	if err != nil {
		t.Fatal(err)
	}
	personal, err := keysRepo.Create(t.Context(), models.APIKey{SubjectID: person.Sub.ID, Name: "old", DisplayPrefix: "old", KeyHash: []byte("x"), CreatedBy: person.Sub.ID})
	if err != nil {
		t.Fatal(err)
	}
	err = ops.RevokePlatformAPIKey(admin, personal.ID)
	if !errors.Is(err, errs.ErrAPIKeyNotFound) {
		t.Errorf("revoking a person's key: %v", err)
	}
	keys, err := ops.ListPlatformAPIKeys(admin)
	if err != nil || len(keys) != 2 {
		t.Errorf("listed %d keys (%v), want 2", len(keys), err)
	}

	err = ops.RevokePlatformAPIKey(admin, first.Key.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, ok = ops.KeyProject(t.Context(), first.RawKey)
	if ok {
		t.Error("a revoked key still works")
	}
	_, ok = ops.KeyProject(t.Context(), second.RawKey)
	if !ok {
		t.Error("revoking one key stopped the other")
	}
}
