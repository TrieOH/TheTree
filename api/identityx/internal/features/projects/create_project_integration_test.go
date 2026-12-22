package projects_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/authz"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/keys"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
)

// TestCreateOrgProjectRealDB pins org project creation against a real
// Postgres (testcontainers): the project ships with signing and encryption
// keys in the same transaction, belongs to the org's owner, and gets no
// member rows, since org members reach it through their org role.
func TestCreateOrgProjectRealDB(t *testing.T) {
	pool := testdb.Postgres(t, "../../../db/migrations")
	tx := database.NewPGXTxRunner(pool)

	ctx := context.Background()
	q := sqlc.New(pool)
	r := testrepos.New(q)

	authzSvc := authz.New(r.Organizations, r.Projects, r.PlatformRoles)
	keysMgr := keys.NewManager(r.CryptoKeys, r.Projects, keys.Config{
		KeyLifetime:    168 * time.Hour,
		RefreshTTL:     7 * time.Hour,
		RotateInterval: 1 * time.Hour,
	}, keys.WithKeyGen(func(models.CryptoKeyType) (*crypto.KeyPair, error) {
		return &crypto.KeyPair{Public: "pub", EncryptedPrivate: "enc", Algorithm: "test"}, nil
	}))
	ops := projects.New(projects.Deps{
		Legal: r.LegalOps(tx, nil), Directory: r.Projects, Transfers: r.TransferOps(tx, nil, r.LegalOps(tx, nil)),
		Projects: r.Projects,
		Orgs:     r.Organizations,
		Actors:   r.Actors,
		Keys:     keysMgr,
		Authz:    authzSvc,
		Tx:       tx,
	})

	// org owner (platform actor) with a member row, so CheckOrg admits them
	email := "owner@trieoh.com"
	actor, err := r.Actors.Register(ctx, models.Actor{
		AuthMethod: models.PasswordAuthMethod,
		Email:      &email,
		Type:       models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	org, err := r.Organizations.Create(ctx, models.Organization{
		OwnerID: actor.ID,
		Name:    "Test Org",
		Slug:    "testorg",
	})
	if err != nil {
		t.Fatalf("create org: %v", err)
	}
	err = r.Organizations.AddMember(ctx, models.OrganizationMember{
		OrganizationID: org.ID,
		ActorID:        actor.ID,
		Role:           models.OrganizationRoleOwner,
	})
	if err != nil {
		t.Fatalf("add owner member: %v", err)
	}

	identCtx := models.WithIdentity(ctx, &models.Identity{
		Sub: models.Subject{ID: actor.ID, Type: models.HumanActorType},
	})

	slug := randLettersSlug()
	created, err := ops.CreateProject(identCtx, models.CreateProjectInput{
		OrganizationID: &org.ID,
		Name:           "Proj",
		BrandSlug:      slug,
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	for _, typ := range []models.CryptoKeyType{models.SigningCryptoKeyType, models.EncryptionCryptoKeyType} {
		key, err := r.CryptoKeys.GetActive(ctx, typ, &created.ID)
		if err != nil {
			t.Fatalf("project %s has no active %s key after org creation: %v", created.ID, typ, err)
		}
		if key.ExpiresAt == nil {
			t.Fatalf("%s key has no expiry — the Key-lifecycle module must stamp a lifetime", typ)
		}
	}

	if created.OrganizationID == nil || *created.OrganizationID != org.ID {
		t.Fatalf("project not in the org: %v", created.OrganizationID)
	}
	if created.OwnerID != org.OwnerID {
		t.Fatalf("project owner = %s, want the org owner %s", created.OwnerID, org.OwnerID)
	}
	rows, err := r.Projects.ListMembers(ctx, created.ID)
	if err != nil {
		t.Fatalf("list member rows: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("org project got %d member rows, want none", len(rows))
	}

	listed, err := ops.ListProjects(identCtx, &org.ID)
	if err != nil || len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("ListProjects(org) = %v, %v; want the new project", listed, err)
	}
	own, err := ops.ListProjects(identCtx, nil)
	if err != nil || len(own) != 0 {
		t.Fatalf("ListProjects(nil) = %v, %v; want no personal projects", own, err)
	}
}

// randLettersSlug builds a brand slug satisfying the schema constraint
// (^[a-z]+$, length 3–32): pure lowercase letters.
func randLettersSlug() string {
	var sb strings.Builder
	for _, c := range uuid.New() {
		sb.WriteByte('a' + c%26)
	}
	return "proj" + sb.String()[:8]
}
