package projects_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/keys"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"
	"IdentityX/models"
	"lib/crypto"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
)

func seedTestActor(t *testing.T, r *testrepos.Repos, email string) *models.Actor {
	t.Helper()
	a, err := r.Actors.Register(context.Background(), models.Actor{
		AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("register %s: %v", email, err)
	}
	return a
}

func testActorCtx(a *models.Actor) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: a.ID, Type: models.HumanActorType},
	})
}

type projMemberMgmtFixture struct {
	ctx         context.Context
	q           *sqlc.Queries
	r           *testrepos.Repos
	authzSvc    *authz.Service
	orgOps      *organizations.Operations
	projOps     *projects.Operations
	apiKeyOps   *api_keys.Operations
	authnOps    *authn.Operations
	proj        *models.Project
	alice       *models.Actor
	bob         *models.Actor
	carol       *models.Actor
	dave        *models.Actor
	aliceCtx    context.Context
	bobCtx      context.Context
	carolCtx    context.Context
	aliceHandle string
	alicePfp    string
	bobHandle   string
}

func newProjMemberMgmtFixture(t *testing.T) *projMemberMgmtFixture {
	t.Helper()
	pool := testdb.Postgres(t, "../../../db/migrations")
	tx := database.NewPGXTxRunner(pool)
	ctx := context.Background()
	q := sqlc.New(pool)
	r := testrepos.New(q)
	authzSvc := authz.New(r.Organizations, r.Projects, r.PlatformRoles)

	keysMgr := keys.NewManager(r.CryptoKeys, r.Projects, keys.Config{
		KeyLifetime: 168 * time.Hour, RefreshTTL: 7 * time.Hour, RotateInterval: time.Hour,
	}, keys.WithKeyGen(func(models.CryptoKeyType) (*crypto.KeyPair, error) {
		return &crypto.KeyPair{Public: "pub", EncryptedPrivate: "enc", Algorithm: "test"}, nil
	}))

	orgOps := organizations.New(organizations.Deps{
		Transfers: r.TransferOps(tx, nil, r.LegalOps(tx, nil)),
		Actors:    r.Actors, Orgs: r.Organizations, Profiles: r.Profiles, Schemas: r.ProfileSchemas, Authz: authzSvc, Tx: tx,
	})
	projOps := projects.New(projects.Deps{
		Legal: r.LegalOps(tx, nil), Directory: r.Projects, Transfers: r.TransferOps(tx, nil, r.LegalOps(tx, nil)),
		Projects: r.Projects, Orgs: r.Organizations, Actors: r.Actors, Keys: keysMgr, Authz: authzSvc, Tx: tx, Domains: r.Projects,
	})
	apiKeyOps := api_keys.New(api_keys.Deps{
		HmacSecret: []byte("test-hmac-secret-32-bytes-long!!"), Actors: r.Actors, APIKeys: r.APIKeys, Projects: r.Projects, Authz: authzSvc, Audit: r.Audit(), Tx: tx,
	})
	authnOps := authn.New(authn.Deps{
		Actors: r.Actors, Projects: r.Projects, Tx: tx,
	})

	alice := seedTestActor(t, r, "alice-proj@trieoh.com")
	bob := seedTestActor(t, r, "bob-proj@trieoh.com")
	carol := seedTestActor(t, r, "carol-proj@trieoh.com")
	dave := seedTestActor(t, r, "dave-proj@trieoh.com")
	aliceCtx, bobCtx, carolCtx := testActorCtx(alice), testActorCtx(bob), testActorCtx(carol)

	aliceHandle, alicePfp := "alice-p", "https://cdn.example.com/alice.png"
	_, err := r.Profiles.Upsert(ctx, models.ActorProfile{
		ActorID: alice.ID, Handle: &aliceHandle, PfpURL: &alicePfp, Profile: json.RawMessage(`{}`), SchemaVersion: 1,
	})
	if err != nil {
		t.Fatalf("upsert alice profile: %v", err)
	}
	bobHandle := "bob-p"
	_, err = r.Profiles.Upsert(ctx, models.ActorProfile{
		ActorID: bob.ID, Handle: &bobHandle, Profile: json.RawMessage(`{}`), SchemaVersion: 1,
	})
	if err != nil {
		t.Fatalf("upsert bob profile: %v", err)
	}

	proj, err := projOps.CreateProject(aliceCtx, models.CreateProjectInput{
		Name: "Transferable Project", BrandSlug: randLettersSlug(),
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	for _, m := range []uuid.UUID{bob.ID, carol.ID} {
		err = r.Projects.AddMember(ctx, models.ProjectMember{
			ProjectID: proj.ID, ActorID: m, Role: models.ProjectRoleMember, Metadata: json.RawMessage(`{}`),
		})
		if err != nil {
			t.Fatalf("AddMember: %v", err)
		}
	}

	return &projMemberMgmtFixture{
		ctx: ctx, q: q, r: r, authzSvc: authzSvc, orgOps: orgOps, projOps: projOps, apiKeyOps: apiKeyOps, authnOps: authnOps,
		proj: proj, alice: alice, bob: bob, carol: carol, dave: dave,
		aliceCtx: aliceCtx, bobCtx: bobCtx, carolCtx: carolCtx,
		aliceHandle: aliceHandle, alicePfp: alicePfp, bobHandle: bobHandle,
	}
}

func TestProjectMembersTransferAndSoftDeleteRealDB(t *testing.T) {
	f := newProjMemberMgmtFixture(t)
	t.Run("enriched members role update and leave", f.testMembersRoleAndLeave)
	t.Run("transfer personal to org and org to org", f.testTransferToOrgs)
	t.Run("transfer org to personal and personal to personal", f.testTransferToPersonal)
	t.Run("soft delete domain reuse and auth rejection", f.testSoftDelete)
}

func (f *projMemberMgmtFixture) testMembersRoleAndLeave(t *testing.T) {
	members, err := f.projOps.ListProjectMembers(f.aliceCtx, f.proj.ID)
	if err != nil {
		t.Fatalf("ListProjectMembers: %v", err)
	}
	byID := map[uuid.UUID]models.ProjectMember{}
	for _, m := range members {
		byID[m.ActorID] = m
	}
	if m := byID[f.alice.ID]; m.Email == nil || *m.Email != "alice-proj@trieoh.com" || m.Handle == nil || *m.Handle != f.aliceHandle || m.PfpURL == nil || *m.PfpURL != f.alicePfp {
		t.Fatalf("unexpected enriched alice member: %+v", m)
	}

	updatedBob, err := f.projOps.UpdateProjectMemberRole(f.aliceCtx, models.UpdateProjectMemberRoleInput{
		ProjectID: f.proj.ID, ActorID: f.bob.ID, Role: models.ProjectRoleAdmin,
	})
	if err != nil || updatedBob.Role != models.ProjectRoleAdmin || updatedBob.Handle == nil || *updatedBob.Handle != f.bobHandle {
		t.Fatalf("UpdateProjectMemberRole bob->admin: got (%+v, %v)", updatedBob, err)
	}
	err = f.projOps.LeaveProject(f.aliceCtx, f.proj.ID)
	if !errors.Is(err, errs.ErrOwnerCannotLeaveProject) {
		t.Fatalf("owner leave project: want ErrOwnerCannotLeaveProject, got %v", err)
	}
	err = f.projOps.LeaveProject(f.carolCtx, f.proj.ID)
	if err != nil {
		t.Fatalf("carol leave project: %v", err)
	}
}

func (f *projMemberMgmtFixture) testTransferToOrgs(t *testing.T) {
	orgA, err := f.orgOps.CreateOrganization(f.aliceCtx, models.CreateOrganizationInput{Name: "Org Alpha", Slug: "org-alpha-t"})
	if err != nil {
		t.Fatalf("create orgA: %v", err)
	}
	err = f.r.Organizations.AddMember(f.ctx, models.OrganizationMember{
		OrganizationID: orgA.ID, ActorID: f.bob.ID, Role: models.OrganizationRoleMember,
	})
	if err != nil {
		t.Fatalf("add bob to orgA: %v", err)
	}
	orgB, err := f.orgOps.CreateOrganization(testActorCtx(f.dave), models.CreateOrganizationInput{Name: "Org Beta", Slug: "org-beta-t"})
	if err != nil {
		t.Fatalf("create orgB: %v", err)
	}

	// Non-member in orgB -> 404; member-only in orgB -> 403.
	_, err = f.projOps.TransferProject(f.aliceCtx, models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetOrganizationID: &orgB.ID,
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("transfer to non-member orgB: want 404, got %v", err)
	}
	err = f.r.Organizations.AddMember(f.ctx, models.OrganizationMember{
		OrganizationID: orgB.ID, ActorID: f.alice.ID, Role: models.OrganizationRoleMember,
	})
	if err != nil {
		t.Fatalf("add alice to orgB: %v", err)
	}
	_, err = f.projOps.TransferProject(f.aliceCtx, models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetOrganizationID: &orgB.ID,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("transfer to member-only orgB: want 403, got %v", err)
	}

	// (1) personal -> orgA: bob's redundant direct row is removed.
	p1, err := f.projOps.TransferProject(f.aliceCtx, models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetOrganizationID: &orgA.ID,
	})
	if err != nil || p1.OrganizationID == nil || *p1.OrganizationID != orgA.ID || p1.OwnerID != orgA.OwnerID {
		t.Fatalf("personal->orgA: got (%+v, %v)", p1, err)
	}
	err = f.projOps.LeaveProject(f.bobCtx, f.proj.ID)
	if !errors.Is(err, errs.ErrNotDirectProjectMember) {
		t.Fatalf("inherited bob LeaveProject: want ErrNotDirectProjectMember, got %v", err)
	}
	f.assertBobInheritedMember(t)

	// (2) orgA -> orgB.
	_, err = f.r.Organizations.UpdateMemberRole(f.ctx, f.alice.ID, orgB.ID, models.OrganizationRoleAdmin)
	if err != nil {
		t.Fatalf("promote alice in orgB: %v", err)
	}
	p2, err := f.projOps.TransferProject(f.aliceCtx, models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetOrganizationID: &orgB.ID,
	})
	if err != nil || p2.OrganizationID == nil || *p2.OrganizationID != orgB.ID || p2.OwnerID != f.dave.ID {
		t.Fatalf("orgA->orgB: got (%+v, %v)", p2, err)
	}
}

func (f *projMemberMgmtFixture) assertBobInheritedMember(t *testing.T) {
	t.Helper()
	orgProjMembers, err := f.projOps.ListProjectMembers(f.aliceCtx, f.proj.ID)
	if err != nil {
		t.Fatalf("ListProjectMembers in orgA: %v", err)
	}
	for _, m := range orgProjMembers {
		if m.ActorID == f.bob.ID && m.Inherited && m.Email != nil && *m.Email == "bob-proj@trieoh.com" && m.Handle != nil && *m.Handle == f.bobHandle {
			return
		}
	}
	t.Fatalf("expected bob as enriched inherited member, got %+v", orgProjMembers)
}

func (f *projMemberMgmtFixture) testTransferToPersonal(t *testing.T) {
	// (3) orgB -> personal (dave transfers to alice).
	p3, err := f.projOps.TransferProject(testActorCtx(f.dave), models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetActorID: &f.alice.ID,
	})
	if err != nil || p3.OrganizationID != nil || p3.OwnerID != f.alice.ID {
		t.Fatalf("orgB->personal: got (%+v, %v)", p3, err)
	}
	aliceDirect, err := f.r.Projects.GetMember(f.ctx, f.alice.ID, f.proj.ID)
	if err != nil || aliceDirect.Role != models.ProjectRoleOwner {
		t.Fatalf("alice direct row after org->personal: (%+v, %v)", aliceDirect, err)
	}

	// (4) personal -> personal (alice transfers to bob; alice demoted to admin).
	p4, err := f.projOps.TransferProject(f.aliceCtx, models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetActorID: &f.bob.ID,
	})
	if err != nil || p4.OrganizationID != nil || p4.OwnerID != f.bob.ID {
		t.Fatalf("personal->personal: got (%+v, %v)", p4, err)
	}
	bobDirect, err := f.r.Projects.GetMember(f.ctx, f.bob.ID, f.proj.ID)
	if err != nil || bobDirect.Role != models.ProjectRoleOwner {
		t.Fatalf("bob direct row after personal->personal: (%+v, %v)", bobDirect, err)
	}
	aliceAfter, err := f.r.Projects.GetMember(f.ctx, f.alice.ID, f.proj.ID)
	if err != nil || aliceAfter.Role != models.ProjectRoleAdmin {
		t.Fatalf("alice direct row after personal->personal: (%+v, %v), want admin", aliceAfter, err)
	}
}

func (f *projMemberMgmtFixture) testSoftDelete(t *testing.T) {
	domain := "reusable.example.com"
	tok := "tok-1"
	_, err := f.r.Projects.SetDomain(f.ctx, f.proj.ID, &domain, &tok)
	if err != nil {
		t.Fatalf("SetDomain: %v", err)
	}
	_, err = f.r.Projects.MarkDomainVerified(f.ctx, f.proj.ID, domain, time.Now())
	if err != nil {
		t.Fatalf("MarkDomainVerified: %v", err)
	}

	minted, err := f.apiKeyOps.CreateAPIKey(f.bobCtx, nil, new("k1"), new("test"), nil, f.proj.ID)
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	inv, err := f.q.CreateInvitation(f.ctx, sqlc.CreateInvitationParams{
		TargetKind: "project",
		ProjectID:  &f.proj.ID,
		Email:      "proj-invitee@trieoh.com",
		Role:       "member",
		InvitedBy:  f.bob.ID,
		TokenHash:  uuid.New().String(),
		ExpiresAt:  time.Now().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateInvitation: %v", err)
	}

	err = f.projOps.DeleteProject(f.bobCtx, f.proj.ID)
	if err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}

	invAfter, err := f.q.GetInvitationByID(f.ctx, inv.ID)
	if err != nil || invAfter.Status != "revoked" {
		t.Fatalf("project invitation status = %q (err=%v), want revoked", invAfter.Status, err)
	}
	_, err = f.projOps.GetProject(f.bobCtx, f.proj.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("GetProject deleted: want 404, got %v", err)
	}
	err = f.authzSvc.CheckProject(f.bobCtx, f.proj.ID, models.ProjectRoleMember)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("CheckProject deleted: want 404, got %v", err)
	}
	bobList, err := f.projOps.ListProjects(f.bobCtx, nil)
	if err != nil || len(bobList) != 0 {
		t.Fatalf("ListProjects for bob after delete = (%+v, %v), want empty", bobList, err)
	}
	_, err = f.apiKeyOps.Authenticate(f.ctx, minted.RawKey)
	if !errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("API key auth for deleted project: want ErrInvalidAPIKey, got %v", err)
	}
	_, err = f.authnOps.PostLogin(f.ctx, models.IDXLoginInput{
		Email: "anyone@example.com", Password: "secret", ProjectID: &f.proj.ID,
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("PostLogin for deleted project: want 404, got %v", err)
	}

	// Verified domain is immediately reusable by a new project.
	proj2, err := f.projOps.CreateProject(f.bobCtx, models.CreateProjectInput{
		Name: "Replacement Project", BrandSlug: randLettersSlug(),
	})
	if err != nil {
		t.Fatalf("CreateProject 2: %v", err)
	}
	tok2 := "tok-2"
	_, err = f.r.Projects.SetDomain(f.ctx, proj2.ID, &domain, &tok2)
	if err != nil {
		t.Fatalf("SetDomain on proj2: %v", err)
	}
	_, err = f.r.Projects.MarkDomainVerified(f.ctx, proj2.ID, domain, time.Now())
	if err != nil {
		t.Fatalf("MarkDomainVerified on proj2: %v", err)
	}
}
