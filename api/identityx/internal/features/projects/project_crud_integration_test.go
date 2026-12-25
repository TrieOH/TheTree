package projects_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/TrieOH/ts/kit/values"

	"IdentityX/internal/features/projects"
	"IdentityX/internal/keys"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testops"
	"IdentityX/internal/testseed"
	"IdentityX/models"
	"lib/crypto"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

func TestGetAndUpdateProjectWithLogoURLRealDB(t *testing.T) {
	w := testseed.New(t)
	ctx := context.Background()

	keysMgr := keys.NewManager(w.DB, keys.Config{
		KeyLifetime:    168 * time.Hour,
		RefreshTTL:     7 * time.Hour,
		RotateInterval: 1 * time.Hour,
	}, keys.WithKeyGen(func() (*crypto.KeyPair, error) {
		return &crypto.KeyPair{Public: "pub", EncryptedPrivate: "enc", Algorithm: "test"}, nil
	}))
	ops := projects.New(projects.Deps{
		Legal: testops.Legal(w), DB: w.DB, Transfers: testops.Transfers(w, testops.Legal(w)),
		Keys:  keysMgr,
		Authz: w.Authz, Audit: w.Audit,
	})

	ownerEmail := new("proj-owner@trieoh.com")
	memberEmail := new("proj-member@trieoh.com")
	owner, err := w.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
		AuthMethod: models.PasswordAuthMethod,
		Email:      ownerEmail,
		Type:       models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	member, err := w.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
		AuthMethod: models.PasswordAuthMethod,
		Email:      memberEmail,
		Type:       models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("register member: %v", err)
	}

	ownerCtx := models.WithIdentity(ctx, &models.Identity{Sub: models.Subject{ID: owner.ID, Type: models.HumanActorType}})
	memberCtx := models.WithIdentity(ctx, &models.Identity{Sub: models.Subject{ID: member.ID, Type: models.HumanActorType}})

	logo1 := "https://cdn.example.com/logo1.png"
	created, err := ops.CreateProject(ownerCtx, testseed.Caller(ownerCtx), models.CreateProjectInput{
		Name:      "Logo Project",
		BrandSlug: models.BrandSlug(randLettersSlug()),
		LogoURL:   (*values.Image)(&logo1),
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if created.LogoURL == nil || *created.LogoURL != logo1 {
		t.Fatalf("expected logo_url %q, got %v", logo1, created.LogoURL)
	}

	err = w.DB.AddProjectMember(ctx, sqlc.AddProjectMemberParams{
		ProjectID: created.ID,
		ActorID:   member.ID,
		Role:      models.ProjectRoleMember,
		Metadata:  json.RawMessage("{}"),
	})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	// Member can GetProject, cannot UpdateProject.
	got, err := ops.GetProject(memberCtx, created.ID)
	if err != nil {
		t.Fatalf("GetProject as member: %v", err)
	}
	if got.LogoURL == nil || *got.LogoURL != logo1 {
		t.Fatalf("GetProject logo_url mismatch: %+v", got)
	}

	newName := "Renamed Project"
	logo2 := "https://cdn.example.com/logo2.png"
	_, err = ops.UpdateProject(memberCtx, models.UpdateProjectInput{
		ProjectID: created.ID,
		Name:      &newName,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("UpdateProject as member: want ErrInsufficientRole, got %v", err)
	}

	updated, err := ops.UpdateProject(ownerCtx, models.UpdateProjectInput{
		ProjectID: created.ID,
		Name:      &newName,
		LogoURL:   (*values.Image)(&logo2),
	})
	if err != nil {
		t.Fatalf("UpdateProject as owner: %v", err)
	}
	if updated.Name != newName || updated.LogoURL == nil || *updated.LogoURL != logo2 {
		t.Fatalf("unexpected updated project: %+v", updated)
	}
}
