package organizations_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
)

type orgCRUDFixture struct {
	ops         *organizations.Operations
	org         *models.Organization
	ownerCtx    context.Context
	memberCtx   context.Context
	outsiderCtx context.Context
	initialPfp  string
}

func newOrgCRUDFixture(t *testing.T) *orgCRUDFixture {
	t.Helper()
	pool := testdb.Postgres(t, "../../../db/migrations")
	tx := database.NewPGXTxRunner(pool)
	ctx := context.Background()
	q := sqlc.New(pool)
	r := testrepos.New(q)
	authzSvc := authz.New(r.Organizations, r.Projects, r.PlatformRoles)

	profileOps := profiles.New(profiles.Deps{
		Profiles: r.Profiles, Schemas: r.ProfileSchemas, Actors: r.Actors, Authz: authzSvc,
	})
	err := profileOps.SyncOrganizationSchema(ctx)
	if err != nil {
		t.Fatalf("SyncOrganizationSchema: %v", err)
	}

	orgOps := organizations.New(organizations.Deps{
		Transfers: r.TransferOps(tx, nil, r.LegalOps(tx, nil)),
		Actors:    r.Actors, Orgs: r.Organizations, Profiles: r.Profiles, Schemas: r.ProfileSchemas, Authz: authzSvc, Tx: tx,
	})

	owner := seedActor(t, r, "org-owner@trieoh.com")
	member := seedActor(t, r, "org-member@trieoh.com")
	outsider := seedActor(t, r, "org-outsider@trieoh.com")
	ownerCtx, memberCtx, outsiderCtx := actorCtx(owner), actorCtx(member), actorCtx(outsider)

	pfp := "https://cdn.example.com/org.png"
	visPub := models.ProfileVisibilityPublic
	created, err := orgOps.CreateOrganization(ownerCtx, models.CreateOrganizationInput{
		Name: "TrieOH Labs", Slug: "trieoh-labs", PfpURL: &pfp, Visibility: &visPub,
	})
	if err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}
	err = r.Organizations.AddMember(ctx, models.OrganizationMember{
		OrganizationID: created.ID, ActorID: member.ID, Role: models.OrganizationRoleMember,
	})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	return &orgCRUDFixture{
		ops: orgOps, org: created, ownerCtx: ownerCtx, memberCtx: memberCtx, outsiderCtx: outsiderCtx, initialPfp: pfp,
	}
}

func seedActor(t *testing.T, r *testrepos.Repos, email string) *models.Actor {
	t.Helper()
	a, err := r.Actors.Register(context.Background(), models.Actor{
		AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("register %s: %v", email, err)
	}
	return a
}

func actorCtx(a *models.Actor) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: a.ID, Type: models.HumanActorType},
	})
}

func TestOrganizationCRUDProfileAndListMineRealDB(t *testing.T) {
	f := newOrgCRUDFixture(t)
	if f.org.PfpURL == nil || *f.org.PfpURL != f.initialPfp || f.org.Visibility != models.ProfileVisibilityPublic {
		t.Fatalf("unexpected created org: %+v", f.org)
	}

	t.Run("get organization", f.testGetOrganization)
	t.Run("update organization", f.testUpdateOrganization)
	t.Run("upsert organization profile", f.testUpsertProfile)
	t.Run("list my organizations", f.testListMine)
}

func (f *orgCRUDFixture) testGetOrganization(t *testing.T) {
	got, err := f.ops.GetOrganization(f.memberCtx, f.org.ID)
	if err != nil {
		t.Fatalf("GetOrganization as member: %v", err)
	}
	if got.Slug != "trieoh-labs" || got.PfpURL == nil || *got.PfpURL != f.initialPfp {
		t.Fatalf("unexpected GetOrganization: %+v", got)
	}
	_, err = f.ops.GetOrganization(f.outsiderCtx, f.org.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("outsider want 404, got %v", err)
	}
}

func (f *orgCRUDFixture) testUpdateOrganization(t *testing.T) {
	newName := "TrieOH Core"
	newSlug := "trieoh-core"
	newPfp := "https://cdn.example.com/org2.png"
	visPriv := models.ProfileVisibilityPrivate

	_, err := f.ops.UpdateOrganization(f.memberCtx, models.UpdateOrganizationInput{
		OrganizationID: f.org.ID, Name: &newName,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("member want ErrInsufficientRole, got %v", err)
	}
	updated, err := f.ops.UpdateOrganization(f.ownerCtx, models.UpdateOrganizationInput{
		OrganizationID: f.org.ID, Name: &newName, Slug: &newSlug, Visibility: &visPriv, PfpURL: &newPfp,
	})
	if err != nil {
		t.Fatalf("UpdateOrganization as owner: %v", err)
	}
	if updated.Name != newName || updated.Slug != newSlug || updated.Visibility != visPriv || updated.PfpURL == nil || *updated.PfpURL != newPfp {
		t.Fatalf("unexpected updated org: %+v", updated)
	}
}

func (f *orgCRUDFixture) testUpsertProfile(t *testing.T) {
	_, err := f.ops.UpsertOrganizationProfile(f.ownerCtx, models.UpsertOrganizationProfileInput{
		OrganizationID: f.org.ID, Profile: json.RawMessage(`{"unknown_field": true}`),
	})
	if _, ok := errors.AsType[*errs.ProfileSchemaViolationError](err); !ok {
		t.Fatalf("expected ProfileSchemaViolationError, got %v", err)
	}

	validDoc := json.RawMessage(`{
		"description": "Building developer tools",
		"website": "https://trieoh.com",
		"location": "Sao Paulo",
		"contact_email": "hello@trieoh.com",
		"socials": {"github": "TrieOH", "x": "trieoh"}
	}`)
	prof, err := f.ops.UpsertOrganizationProfile(f.ownerCtx, models.UpsertOrganizationProfileInput{
		OrganizationID: f.org.ID, Profile: validDoc,
	})
	if err != nil {
		t.Fatalf("UpsertOrganizationProfile valid: %v", err)
	}
	if prof.SchemaVersion != 1 || prof.Outdated || prof.PfpURL == nil || *prof.PfpURL != "https://cdn.example.com/org2.png" {
		t.Fatalf("unexpected org profile: %+v", prof)
	}
}

func (f *orgCRUDFixture) testListMine(t *testing.T) {
	mine, err := f.ops.ListMyOrganizations(f.memberCtx)
	if err != nil {
		t.Fatalf("ListMyOrganizations as member: %v", err)
	}
	if len(mine) != 1 || mine[0].ID != f.org.ID || mine[0].Role != models.OrganizationRoleMember || mine[0].Slug != "trieoh-core" {
		t.Fatalf("unexpected member ListMyOrganizations: %+v", mine)
	}
	outsiderMine, err := f.ops.ListMyOrganizations(f.outsiderCtx)
	if err != nil {
		t.Fatalf("ListMyOrganizations as outsider: %v", err)
	}
	if len(outsiderMine) != 0 {
		t.Fatalf("expected 0 orgs for outsider, got %+v", outsiderMine)
	}
}
