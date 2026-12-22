package organizations_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profiles"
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

type orgMemberMgmtFixture struct {
	ctx        context.Context
	q          *sqlc.Queries
	r          *testrepos.Repos
	authzSvc   *authz.Service
	orgOps     *organizations.Operations
	projOps    *projects.Operations
	org        *models.Organization
	owner      *models.Actor
	admin      *models.Actor
	member     *models.Actor
	ownerCtx   context.Context
	adminCtx   context.Context
	memberCtx  context.Context
	ownerPfp   string
	ownerSlug  string
	memberSlug string
}

func newOrgMemberMgmtFixture(t *testing.T) *orgMemberMgmtFixture {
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
		Projects: r.Projects, Orgs: r.Organizations, Actors: r.Actors, Keys: keysMgr, Authz: authzSvc, Tx: tx,
	})

	owner := seedActor(t, r, "owner-mm@trieoh.com")
	admin := seedActor(t, r, "admin-mm@trieoh.com")
	member := seedActor(t, r, "member-mm@trieoh.com")
	ownerCtx, adminCtx, memberCtx := actorCtx(owner), actorCtx(admin), actorCtx(member)

	ownerSlug, ownerPfp := "owner-mm", "https://cdn.example.com/owner.png"
	_, err = r.Profiles.Upsert(ctx, models.ActorProfile{
		ActorID: owner.ID, Handle: &ownerSlug, PfpURL: &ownerPfp, Profile: json.RawMessage(`{}`), SchemaVersion: 1,
	})
	if err != nil {
		t.Fatalf("upsert owner profile: %v", err)
	}
	memberSlug := "member-mm"
	_, err = r.Profiles.Upsert(ctx, models.ActorProfile{
		ActorID: member.ID, Handle: &memberSlug, Profile: json.RawMessage(`{}`), SchemaVersion: 1,
	})
	if err != nil {
		t.Fatalf("upsert member profile: %v", err)
	}

	org, err := orgOps.CreateOrganization(ownerCtx, models.CreateOrganizationInput{
		Name: "Acme Org", Slug: "acme-org",
	})
	if err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}
	err = r.Organizations.AddMember(ctx, models.OrganizationMember{
		OrganizationID: org.ID, ActorID: admin.ID, Role: models.OrganizationRoleAdmin,
	})
	if err != nil {
		t.Fatalf("add admin: %v", err)
	}
	err = r.Organizations.AddMember(ctx, models.OrganizationMember{
		OrganizationID: org.ID, ActorID: member.ID, Role: models.OrganizationRoleMember,
	})
	if err != nil {
		t.Fatalf("add member: %v", err)
	}

	return &orgMemberMgmtFixture{
		ctx: ctx, q: q, r: r, authzSvc: authzSvc, orgOps: orgOps, projOps: projOps,
		org: org, owner: owner, admin: admin, member: member,
		ownerCtx: ownerCtx, adminCtx: adminCtx, memberCtx: memberCtx,
		ownerPfp: ownerPfp, ownerSlug: ownerSlug, memberSlug: memberSlug,
	}
}

func TestOrgMemberManagementTransferAndSoftDeleteRealDB(t *testing.T) {
	f := newOrgMemberMgmtFixture(t)
	t.Run("enriched members", f.testEnrichedMembers)
	t.Run("role updates and leave", f.testRoleUpdatesAndLeave)
	t.Run("transfer ownership", f.testTransferOwnership)
	t.Run("soft delete", f.testSoftDelete)
}

func (f *orgMemberMgmtFixture) testEnrichedMembers(t *testing.T) {
	members, err := f.orgOps.ListOrganizationMembers(f.ownerCtx, f.org.ID)
	if err != nil {
		t.Fatalf("ListOrganizationMembers: %v", err)
	}
	byID := map[uuid.UUID]models.OrganizationMember{}
	for _, m := range members {
		byID[m.ActorID] = m
	}
	if m := byID[f.owner.ID]; m.Email == nil || *m.Email != "owner-mm@trieoh.com" || m.Handle == nil || *m.Handle != f.ownerSlug || m.PfpURL == nil || *m.PfpURL != f.ownerPfp {
		t.Fatalf("unexpected enriched owner member: %+v", m)
	}
	if m := byID[f.member.ID]; m.Email == nil || *m.Email != "member-mm@trieoh.com" || m.Handle == nil || *m.Handle != f.memberSlug {
		t.Fatalf("unexpected enriched regular member: %+v", m)
	}
}

func (f *orgMemberMgmtFixture) testRoleUpdatesAndLeave(t *testing.T) {
	_, err := f.orgOps.UpdateOrganizationMemberRole(f.adminCtx, models.UpdateOrganizationMemberRoleInput{
		OrganizationID: f.org.ID, ActorID: f.member.ID, Role: models.OrganizationRoleOwner,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("admin promote to owner: want ErrInsufficientRole, got %v", err)
	}
	updatedMember, err := f.orgOps.UpdateOrganizationMemberRole(f.adminCtx, models.UpdateOrganizationMemberRoleInput{
		OrganizationID: f.org.ID, ActorID: f.member.ID, Role: models.OrganizationRoleAdmin,
	})
	if err != nil || updatedMember.Role != models.OrganizationRoleAdmin || updatedMember.Email == nil || *updatedMember.Email != "member-mm@trieoh.com" {
		t.Fatalf("admin promote member->admin: got (%+v, %v)", updatedMember, err)
	}
	_, err = f.orgOps.UpdateOrganizationMemberRole(f.ownerCtx, models.UpdateOrganizationMemberRoleInput{
		OrganizationID: f.org.ID, ActorID: f.owner.ID, Role: models.OrganizationRoleAdmin,
	})
	if !errors.Is(err, errs.ErrCannotChangeOwnRole) {
		t.Fatalf("change own role: want ErrCannotChangeOwnRole, got %v", err)
	}

	err = f.orgOps.LeaveOrganization(f.ownerCtx, f.org.ID)
	if !errors.Is(err, errs.ErrOwnerCannotLeaveOrg) {
		t.Fatalf("owner leave: want ErrOwnerCannotLeaveOrg, got %v", err)
	}
	err = f.orgOps.LeaveOrganization(f.memberCtx, f.org.ID)
	if err != nil {
		t.Fatalf("member leave: %v", err)
	}
	_, err = f.orgOps.GetOrganization(f.memberCtx, f.org.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("left member GetOrganization: want 404, got %v", err)
	}
}

func (f *orgMemberMgmtFixture) testTransferOwnership(t *testing.T) {
	childProj, err := f.projOps.CreateProject(f.ownerCtx, models.CreateProjectInput{
		OrganizationID: &f.org.ID, Name: "Org Child", BrandSlug: "orgchild",
	})
	if err != nil {
		t.Fatalf("CreateProject in org: %v", err)
	}
	transferred, err := f.orgOps.TransferOrganizationOwnership(f.ownerCtx, models.TransferOrganizationOwnershipInput{
		OrganizationID: f.org.ID, NewOwnerID: f.admin.ID,
	})
	if err != nil || transferred.OwnerID != f.admin.ID {
		t.Fatalf("TransferOrganizationOwnership: got (%+v, %v)", transferred, err)
	}
	newOwnerMember, err := f.r.Organizations.GetMember(f.ctx, f.admin.ID, f.org.ID)
	if err != nil || newOwnerMember.Role != models.OrganizationRoleOwner {
		t.Fatalf("new owner org_members row: (%+v, %v)", newOwnerMember, err)
	}
	reloadedProj, err := f.r.Projects.GetByID(f.ctx, childProj.ID)
	if err != nil || reloadedProj.OwnerID != f.admin.ID {
		t.Fatalf("child project owner_id not updated: (%+v, %v)", reloadedProj, err)
	}
}

func (f *orgMemberMgmtFixture) testSoftDelete(t *testing.T) {
	// Blocked while active project exists.
	err := f.orgOps.DeleteOrganization(f.adminCtx, f.org.ID)
	if !errors.Is(err, errs.ErrOrgHasActiveProjects) {
		t.Fatalf("DeleteOrganization with active project: want ErrOrgHasActiveProjects, got %v", err)
	}

	orgProjects, err := f.projOps.ListProjects(f.adminCtx, &f.org.ID)
	if err != nil || len(orgProjects) != 1 {
		t.Fatalf("expected 1 org project, got (%+v, %v)", orgProjects, err)
	}
	childProjID := orgProjects[0].ID

	inv, err := f.q.CreateInvitation(f.ctx, sqlc.CreateInvitationParams{
		TargetKind:     "organization",
		OrganizationID: &f.org.ID,
		Email:          "invitee@trieoh.com",
		Role:           "member",
		InvitedBy:      f.admin.ID,
		TokenHash:      uuid.New().String(),
		ExpiresAt:      time.Now().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateInvitation: %v", err)
	}

	err = f.projOps.DeleteProject(f.adminCtx, childProjID)
	if err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	err = f.orgOps.DeleteOrganization(f.adminCtx, f.org.ID)
	if err != nil {
		t.Fatalf("DeleteOrganization after project deleted: %v", err)
	}

	invAfter, err := f.q.GetInvitationByID(f.ctx, inv.ID)
	if err != nil || invAfter.Status != "revoked" {
		t.Fatalf("org invitation status = %q (err=%v), want revoked", invAfter.Status, err)
	}
	_, err = f.orgOps.GetOrganization(f.adminCtx, f.org.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("GetOrganization deleted: want 404, got %v", err)
	}
	err = f.authzSvc.CheckOrg(f.adminCtx, f.org.ID, models.OrganizationRoleMember)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("CheckOrg deleted: want 404, got %v", err)
	}
	mine, err := f.orgOps.ListMyOrganizations(f.adminCtx)
	if err != nil || len(mine) != 0 {
		t.Fatalf("ListMyOrganizations after delete = (%+v, %v), want empty", mine, err)
	}

	// Handle is immediately released and reusable.
	reused, err := f.orgOps.CreateOrganization(f.adminCtx, models.CreateOrganizationInput{
		Name: "Acme Reborn", Slug: "acme-org",
	})
	if err != nil || reused.Slug != "acme-org" || reused.ID == f.org.ID {
		t.Fatalf("reusing deleted org slug: (%+v, %v)", reused, err)
	}
}
