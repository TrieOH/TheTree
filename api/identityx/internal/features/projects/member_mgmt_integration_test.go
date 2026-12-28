package projects_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/keys"
	"IdentityX/internal/features/members"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/rules/authz"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/ops"
	"IdentityX/models"
	"lib/crypto"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

func seedTestActor(t *testing.T, queries *db.DB, email string) *models.Actor {
	t.Helper()
	a, err := queries.RegisterActor(context.Background(), db.RegisterActorParams{AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType})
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
	ctx context.Context

	db          *db.DB
	authzSvc    *authz.Service
	orgOps      *organizations.Operations
	projOps     *projects.Operations
	members     *members.Operations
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
	w := testsetup.New(t)
	ctx := context.Background()

	keysMgr := keys.NewManager(w.DB, keys.Config{
		KeyLifetime: 168 * time.Hour, RefreshTTL: 7 * time.Hour, RotateInterval: time.Hour,
	}, keys.WithKeyGen(func() (*crypto.KeyPair, error) {
		return &crypto.KeyPair{Public: "pub", EncryptedPrivate: "enc", Algorithm: "test"}, nil
	}))

	orgOps := organizations.New(organizations.Deps{
		Members: ops.Members(w), DB: w.DB, Authz: w.Authz, Audit: w.Audit, Transfers: ops.Transfers(w, ops.Legal(w)),
	})
	projOps := projects.New(projects.Deps{
		Members: ops.Members(w), DB: w.DB, Keys: keysMgr, Authz: w.Authz, Audit: w.Audit, Legal: ops.Legal(w), Transfers: ops.Transfers(w, ops.Legal(w)),
	})
	apiKeyOps := api_keys.New(api_keys.Deps{
		HmacSecret: []byte("test-hmac-secret-32-bytes-long!!"), DB: w.DB, Authz: w.Authz, Audit: w.Audit,
	})
	authnOps := authn.New(authn.Deps{
		DB: w.DB, Audit: w.Audit,
	})

	alice := seedTestActor(t, w.DB, "alice-proj@trieoh.com")
	bob := seedTestActor(t, w.DB, "bob-proj@trieoh.com")
	carol := seedTestActor(t, w.DB, "carol-proj@trieoh.com")
	dave := seedTestActor(t, w.DB, "dave-proj@trieoh.com")
	aliceCtx, bobCtx, carolCtx := testActorCtx(alice), testActorCtx(bob), testActorCtx(carol)

	aliceHandle, alicePfp := "alice-p", "https://cdn.example.com/alice.png"
	_, err := w.DB.UpsertActorProfile(ctx, db.UpsertActorProfileParams{
		ActorID: &alice.ID, Handle: &aliceHandle, PfpUrl: &alicePfp, Profile: json.RawMessage(`{}`), SchemaVersion: 1})
	if err != nil {
		t.Fatalf("upsert alice profile: %v", err)
	}
	bobHandle := "bob-p"
	_, err = w.DB.UpsertActorProfile(ctx, db.UpsertActorProfileParams{
		ActorID: &bob.ID, Handle: &bobHandle, Profile: json.RawMessage(`{}`), SchemaVersion: 1})
	if err != nil {
		t.Fatalf("upsert bob profile: %v", err)
	}

	proj, err := projOps.CreateProject(aliceCtx, testsetup.Caller(aliceCtx), models.CreateProjectInput{
		Name: "Transferable Project", BrandSlug: models.BrandSlug(randLettersSlug()),
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	for _, m := range []uuid.UUID{bob.ID, carol.ID} {
		err = w.DB.AddProjectMember(ctx, db.AddProjectMemberParams{
			ProjectID: proj.ID,
			ActorID:   m,
			Role:      models.ProjectRoleMember,
			Metadata:  json.RawMessage(`{}`),
		})
		if err != nil {
			t.Fatalf("AddMember: %v", err)
		}
	}

	return &projMemberMgmtFixture{
		ctx: ctx, db: w.DB, authzSvc: w.Authz, orgOps: orgOps, projOps: projOps, members: members.New(members.Deps{DB: w.DB, Authz: w.Authz, Rules: ops.Members(w), Audit: w.Audit}), apiKeyOps: apiKeyOps, authnOps: authnOps,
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
	list, err := f.members.ListProjectMembers(f.aliceCtx, f.proj.ID)
	if err != nil {
		t.Fatalf("ListProjectMembers: %v", err)
	}
	byID := map[uuid.UUID]models.ProjectMember{}
	for _, m := range list {
		byID[m.ActorID] = m
	}
	if m := byID[f.alice.ID]; m.Email == nil || *m.Email != "alice-proj@trieoh.com" || m.Handle == nil || *m.Handle != f.aliceHandle || m.PfpURL == nil || *m.PfpURL != f.alicePfp {
		t.Fatalf("unexpected enriched alice member: %+v", m)
	}

	updatedBob, err := f.members.UpdateProjectMemberRole(f.aliceCtx, testsetup.Caller(f.aliceCtx), models.UpdateProjectMemberRoleInput{
		ProjectID: f.proj.ID, ActorID: f.bob.ID, Role: models.ProjectRoleAdmin,
	})
	if err != nil || updatedBob.Role != models.ProjectRoleAdmin || updatedBob.Handle == nil || *updatedBob.Handle != f.bobHandle {
		t.Fatalf("UpdateProjectMemberRole bob->admin: got (%+v, %v)", updatedBob, err)
	}
	err = f.members.LeaveProject(f.aliceCtx, testsetup.Caller(f.aliceCtx), f.proj.ID)
	if !errors.Is(err, errs.ErrOwnerCannotLeaveProject) {
		t.Fatalf("owner leave project: want ErrOwnerCannotLeaveProject, got %v", err)
	}
	err = f.members.LeaveProject(f.carolCtx, testsetup.Caller(f.carolCtx), f.proj.ID)
	if err != nil {
		t.Fatalf("carol leave project: %v", err)
	}
}

func (f *projMemberMgmtFixture) testTransferToOrgs(t *testing.T) {
	orgA, err := f.orgOps.CreateOrganization(f.aliceCtx, testsetup.Caller(f.aliceCtx), models.CreateOrganizationInput{Name: "Org Alpha", Slug: "org-alpha-t"})
	if err != nil {
		t.Fatalf("create orgA: %v", err)
	}
	err = f.db.AddOrganizationMember(f.ctx, db.AddOrganizationMemberParams{
		ActorID:        f.bob.ID,
		OrganizationID: orgA.ID,
		Role:           models.OrganizationRoleMember,
	})
	if err != nil {
		t.Fatalf("add bob to orgA: %v", err)
	}
	orgB, err := f.orgOps.CreateOrganization(testActorCtx(f.dave), testsetup.Caller(testActorCtx(f.dave)), models.CreateOrganizationInput{Name: "Org Beta", Slug: "org-beta-t"})
	if err != nil {
		t.Fatalf("create orgB: %v", err)
	}

	// Non-member in orgB -> 404; member-only in orgB -> 403.
	_, err = f.projOps.TransferProject(f.aliceCtx, testsetup.Caller(f.aliceCtx), models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetOrganizationID: &orgB.ID,
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("transfer to non-member orgB: want 404, got %v", err)
	}
	err = f.db.AddOrganizationMember(f.ctx, db.AddOrganizationMemberParams{
		ActorID:        f.alice.ID,
		OrganizationID: orgB.ID,
		Role:           models.OrganizationRoleMember,
	})
	if err != nil {
		t.Fatalf("add alice to orgB: %v", err)
	}
	_, err = f.projOps.TransferProject(f.aliceCtx, testsetup.Caller(f.aliceCtx), models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetOrganizationID: &orgB.ID,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("transfer to member-only orgB: want 403, got %v", err)
	}

	// (1) personal -> orgA: bob's redundant direct row is removed.
	p1, err := f.projOps.TransferProject(f.aliceCtx, testsetup.Caller(f.aliceCtx), models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetOrganizationID: &orgA.ID,
	})
	if err != nil || p1.OrganizationID == nil || *p1.OrganizationID != orgA.ID || p1.OwnerID != orgA.OwnerID {
		t.Fatalf("personal->orgA: got (%+v, %v)", p1, err)
	}
	err = f.members.LeaveProject(f.bobCtx, testsetup.Caller(f.bobCtx), f.proj.ID)
	if !errors.Is(err, errs.ErrNotDirectProjectMember) {
		t.Fatalf("inherited bob LeaveProject: want ErrNotDirectProjectMember, got %v", err)
	}
	f.assertBobInheritedMember(t)

	// (2) orgA -> orgB.
	_, err = f.db.UpdateOrganizationMemberRole(f.ctx, db.UpdateOrganizationMemberRoleParams{
		Role:           models.OrganizationRoleAdmin,
		OrganizationID: orgB.ID,
		ActorID:        f.alice.ID,
	})
	if err != nil {
		t.Fatalf("promote alice in orgB: %v", err)
	}
	p2, err := f.projOps.TransferProject(f.aliceCtx, testsetup.Caller(f.aliceCtx), models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetOrganizationID: &orgB.ID,
	})
	if err != nil || p2.OrganizationID == nil || *p2.OrganizationID != orgB.ID || p2.OwnerID != f.dave.ID {
		t.Fatalf("orgA->orgB: got (%+v, %v)", p2, err)
	}
}

func (f *projMemberMgmtFixture) assertBobInheritedMember(t *testing.T) {
	t.Helper()
	orgProjMembers, err := f.members.ListProjectMembers(f.aliceCtx, f.proj.ID)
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
	p3, err := f.projOps.TransferProject(testActorCtx(f.dave), testsetup.Caller(testActorCtx(f.dave)), models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetActorID: &f.alice.ID,
	})
	if err != nil || p3.OrganizationID != nil || p3.OwnerID != f.alice.ID {
		t.Fatalf("orgB->personal: got (%+v, %v)", p3, err)
	}
	aliceDirect, err := f.db.GetProjectMemberByID(f.ctx, db.GetProjectMemberByIDParams{ActorID: f.alice.ID, ProjectID: f.proj.ID})
	if err != nil || aliceDirect.Role != models.ProjectRoleOwner {
		t.Fatalf("alice direct row after org->personal: (%+v, %v)", aliceDirect, err)
	}

	// (4) personal -> personal (alice transfers to bob; alice is out).
	p4, err := f.projOps.TransferProject(f.aliceCtx, testsetup.Caller(f.aliceCtx), models.TransferProjectInput{
		ProjectID: f.proj.ID, TargetActorID: &f.bob.ID,
	})
	if err != nil || p4.OrganizationID != nil || p4.OwnerID != f.bob.ID {
		t.Fatalf("personal->personal: got (%+v, %v)", p4, err)
	}
	bobDirect, err := f.db.GetProjectMemberByID(f.ctx, db.GetProjectMemberByIDParams{ActorID: f.bob.ID, ProjectID: f.proj.ID})
	if err != nil || bobDirect.Role != models.ProjectRoleOwner {
		t.Fatalf("bob direct row after personal->personal: (%+v, %v)", bobDirect, err)
	}
	aliceAfter, err := f.db.GetProjectMemberByID(f.ctx, db.GetProjectMemberByIDParams{ActorID: f.alice.ID, ProjectID: f.proj.ID})
	if err != nil || aliceAfter != nil {
		t.Fatalf("alice direct row after personal->personal: (%+v, %v), want none", aliceAfter, err)
	}
}

func (f *projMemberMgmtFixture) testSoftDelete(t *testing.T) {
	domain := new("reusable.example.com")
	tok := new("tok-1")
	_, err := f.db.SetProjectDomain(f.ctx, db.SetProjectDomainParams{ID: f.proj.ID, Domain: domain, DomainToken: tok})
	if err != nil {
		t.Fatalf("SetDomain: %v", err)
	}
	_, err = f.db.MarkProjectDomainVerified(f.ctx, db.MarkProjectDomainVerifiedParams{ID: f.proj.ID, Domain: domain, Now: new(time.Now())})
	if err != nil {
		t.Fatalf("MarkDomainVerified: %v", err)
	}

	service, err := f.db.RegisterActor(f.ctx, db.RegisterActorParams{ProjectID: &f.proj.ID, AuthMethod: models.APIKeyAuthMethod, Type: models.ServiceActorType})
	if err != nil {
		t.Fatalf("RegisterActor: %v", err)
	}
	minted, err := f.apiKeyOps.CreateAPIKey(f.bobCtx, testsetup.Caller(f.bobCtx), service.ID, new("k1"), new("test"), nil, f.proj.ID)
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	inv, err := f.db.CreateInvitation(f.ctx, db.CreateInvitationParams{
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

	err = f.projOps.DeleteProject(f.bobCtx, testsetup.Caller(f.bobCtx), f.proj.ID)
	if err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}

	invAfter, err := f.db.GetInvitationByID(f.ctx, inv.ID)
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
	bobList, err := f.projOps.ListProjects(f.bobCtx, testsetup.Caller(f.bobCtx), nil)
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
	proj2, err := f.projOps.CreateProject(f.bobCtx, testsetup.Caller(f.bobCtx), models.CreateProjectInput{
		Name: "Replacement Project", BrandSlug: models.BrandSlug(randLettersSlug()),
	})
	if err != nil {
		t.Fatalf("CreateProject 2: %v", err)
	}
	tok2 := new("tok-2")
	_, err = f.db.SetProjectDomain(f.ctx, db.SetProjectDomainParams{ID: proj2.ID, Domain: domain, DomainToken: tok2})
	if err != nil {
		t.Fatalf("SetDomain on proj2: %v", err)
	}
	_, err = f.db.MarkProjectDomainVerified(f.ctx, db.MarkProjectDomainVerifiedParams{ID: proj2.ID, Domain: domain, Now: new(time.Now())})
	if err != nil {
		t.Fatalf("MarkDomainVerified on proj2: %v", err)
	}
}
