package api_keys_test

import (
	"context"
	"testing"

	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"
	"lib/apikeys"
)

func TestAPIKeyCacheInvalidatedOnRevokeRealDB(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB cache invalidation test in -short mode")
	}

	w := testseed.New(t)
	ctx := context.Background()

	email := new("revoke-cache@acme.test")
	actor, err := w.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
		AuthMethod:   models.PasswordAuthMethod,
		PasswordHash: new("hash"),
		Email:        email,
		Type:         models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("RegisterActor: %v", err)
	}
	proj, err := w.DB.CreateProject(ctx, sqlc.CreateProjectParams{
		OwnerID:   new(actor.ID),
		Name:      "Cache Project",
		BrandSlug: "cacheproj",
		Metadata:  []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	service := w.Actor("svc@acme.test", testseed.InProject(proj.ID), testseed.OfType(models.ServiceActorType))

	secret := []byte("benchmark-hmac-secret-32-bytes!!")
	gen, err := apikeys.GenerateAPIKey("cacheproj", "prod", secret)
	if err != nil {
		t.Fatalf("GenerateAPIKey: %v", err)
	}
	created, err := w.DB.CreateApiKey(ctx, sqlc.CreateApiKeyParams{
		SubjectID:     service.ID,
		ProjectID:     &proj.ID,
		Name:          "revokable-key",
		DisplayPrefix: gen.DisplayPrefix,
		KeyHash:       gen.Hash,
		CreatedBy:     new(actor.ID),
	})
	if err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}

	ops := api_keys.New(api_keys.Deps{
		HmacSecret: secret,
		DB:         w.DB,
		Authz:      w.Authz, Audit: w.Audit,
	})

	_, err = ops.Authenticate(ctx, gen.Raw)
	if err != nil {
		t.Fatalf("initial Authenticate: %v", err)
	}

	w.ProjectMember(proj, actor, models.ProjectRoleOwner)
	err = ops.RevokeAPIKey(testseed.As(actor), proj.ID, created.ID, nil)
	if err != nil {
		t.Fatalf("RevokeAPIKey: %v", err)
	}
	_, err = ops.Authenticate(ctx, gen.Raw)
	if err == nil {
		t.Fatalf("expected Authenticate to fail right after its revocation")
	}
}
