package organizations_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"IdentityX/gen/db"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/ops"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/patch"
	"github.com/TrieOH/ts/kit/types"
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
	w := testsetup.New(t)
	ctx := context.Background()

	_, err := w.DB.UpsertProfileSchema(ctx, profiles.OrganizationSchema())
	if err != nil {
		t.Fatalf("organization schema: %v", err)
	}

	orgOps := organizations.New(organizations.Deps{
		Members: ops.Members(w), DB: w.DB, Authz: w.Authz, Audit: w.Audit, Transfers: ops.Transfers(w, ops.Legal(w)),
	})

	owner := seedActor(t, w.DB, "org-owner@trieoh.com")
	member := seedActor(t, w.DB, "org-member@trieoh.com")
	outsider := seedActor(t, w.DB, "org-outsider@trieoh.com")
	ownerCtx, memberCtx, outsiderCtx := actorCtx(owner), actorCtx(member), actorCtx(outsider)

	pfp := "https://cdn.example.com/org.png"
	visPub := new(models.ProfileVisibilityPublic)
	created, err := orgOps.CreateOrganization(ownerCtx, testsetup.Caller(ownerCtx), models.CreateOrganizationInput{
		Name: "TrieOH Labs", Slug: "trieoh-labs", PfpURL: (*types.Image)(&pfp), Visibility: visPub,
	})
	if err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}
	err = w.DB.AddOrganizationMember(ctx, db.AddOrganizationMemberParams{
		ActorID:        member.ID,
		OrganizationID: created.ID,
		Role:           models.OrganizationRoleMember,
	})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	return &orgCRUDFixture{
		ops: orgOps, org: created, ownerCtx: ownerCtx, memberCtx: memberCtx, outsiderCtx: outsiderCtx, initialPfp: pfp,
	}
}

func seedActor(t *testing.T, queries *db.DB, email string) *models.Actor {
	t.Helper()
	a, err := queries.RegisterActor(context.Background(), db.RegisterActorParams{AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType})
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
		OrganizationID: f.org.ID, Name: &newName, Slug: (*models.Handle)(&newSlug), Visibility: &visPriv, PfpURL: patch.To((*types.Image)(&newPfp)),
	})
	if err != nil {
		t.Fatalf("UpdateOrganization as owner: %v", err)
	}
	if updated.Name != newName || updated.Slug != newSlug || updated.Visibility != visPriv || updated.PfpURL == nil || *updated.PfpURL != newPfp {
		t.Fatalf("unexpected updated org: %+v", updated)
	}
	kept, err := f.ops.UpdateOrganization(f.ownerCtx, models.UpdateOrganizationInput{OrganizationID: f.org.ID, Name: &newName})
	if err != nil || kept.PfpURL == nil {
		t.Fatalf("a picture left out: %+v, %v", kept, err)
	}
	cleared, err := f.ops.UpdateOrganization(f.ownerCtx, models.UpdateOrganizationInput{OrganizationID: f.org.ID, PfpURL: patch.To[types.Image](nil)})
	if err != nil || cleared.PfpURL != nil {
		t.Fatalf("a picture sent as null: %+v, %v", cleared, err)
	}
	_, err = f.ops.UpdateOrganization(f.ownerCtx, models.UpdateOrganizationInput{OrganizationID: f.org.ID, PfpURL: patch.To((*types.Image)(&newPfp))})
	if err != nil {
		t.Fatal(err)
	}
}

func (f *orgCRUDFixture) testUpsertProfile(t *testing.T) {
	_, err := f.ops.UpsertOrganizationProfile(f.ownerCtx, models.UpsertOrganizationProfileInput{
		OrganizationID: f.org.ID, Profile: json.RawMessage(`{"unknown_field": true}`),
	})
	if _, ok := errors.AsType[*models.ProfileSchemaViolationError](err); !ok {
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
	mine, err := f.ops.ListMyOrganizations(f.memberCtx, testsetup.Caller(f.memberCtx))
	if err != nil {
		t.Fatalf("ListMyOrganizations as member: %v", err)
	}
	if len(mine) != 1 || mine[0].ID != f.org.ID || mine[0].Role != models.OrganizationRoleMember || mine[0].Slug != "trieoh-core" {
		t.Fatalf("unexpected member ListMyOrganizations: %+v", mine)
	}
	outsiderMine, err := f.ops.ListMyOrganizations(f.outsiderCtx, testsetup.Caller(f.outsiderCtx))
	if err != nil {
		t.Fatalf("ListMyOrganizations as outsider: %v", err)
	}
	if len(outsiderMine) != 0 {
		t.Fatalf("expected 0 orgs for outsider, got %+v", outsiderMine)
	}
}
