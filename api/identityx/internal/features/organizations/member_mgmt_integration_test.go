package organizations_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/keys"
	"IdentityX/internal/features/members"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/rules/authz"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/ops"
	"IdentityX/models"
	"lib/crypto"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

type orgMemberMgmtFixture struct {
	ctx        context.Context
	db         *db.DB
	authzSvc   *authz.Service
	orgOps     *organizations.Operations
	projOps    *projects.Operations
	members    *members.Operations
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
	w := testsetup.New(t)
	ctx := context.Background()

	_, err := w.DB.UpsertProfileSchema(ctx, profiles.OrganizationSchema())
	if err != nil {
		t.Fatalf("organization schema: %v", err)
	}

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

	owner := seedActor(t, w.DB, "owner-mm@trieoh.com")
	admin := seedActor(t, w.DB, "admin-mm@trieoh.com")
	member := seedActor(t, w.DB, "member-mm@trieoh.com")
	ownerCtx, adminCtx, memberCtx := actorCtx(owner), actorCtx(admin), actorCtx(member)

	ownerSlug, ownerPfp := "owner-mm", "https://cdn.example.com/owner.png"
	_, err = w.DB.UpsertActorProfile(ctx, db.UpsertActorProfileParams{
		ActorID: &owner.ID, Handle: &ownerSlug, PfpUrl: &ownerPfp, Profile: json.RawMessage(`{}`), SchemaVersion: 1})
	if err != nil {
		t.Fatalf("upsert owner profile: %v", err)
	}
	memberSlug := "member-mm"
	_, err = w.DB.UpsertActorProfile(ctx, db.UpsertActorProfileParams{
		ActorID: &member.ID, Handle: &memberSlug, Profile: json.RawMessage(`{}`), SchemaVersion: 1})
	if err != nil {
		t.Fatalf("upsert member profile: %v", err)
	}

	org, err := orgOps.CreateOrganization(ownerCtx, testsetup.Caller(ownerCtx), models.CreateOrganizationInput{
		Name: "Acme Org", Slug: "acme-org",
	})
	if err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}
	err = w.DB.AddOrganizationMember(ctx, db.AddOrganizationMemberParams{
		ActorID:        admin.ID,
		OrganizationID: org.ID,
		Role:           models.OrganizationRoleAdmin,
	})
	if err != nil {
		t.Fatalf("add admin: %v", err)
	}
	err = w.DB.AddOrganizationMember(ctx, db.AddOrganizationMemberParams{
		ActorID:        member.ID,
		OrganizationID: org.ID,
		Role:           models.OrganizationRoleMember,
	})
	if err != nil {
		t.Fatalf("add member: %v", err)
	}

	return &orgMemberMgmtFixture{
		ctx: ctx, db: w.DB, authzSvc: w.Authz, orgOps: orgOps, projOps: projOps, members: members.New(members.Deps{DB: w.DB, Authz: w.Authz, Rules: ops.Members(w), Audit: w.Audit}),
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
	list, err := f.members.ListOrganizationMembers(f.ownerCtx, f.org.ID)
	if err != nil {
		t.Fatalf("ListOrganizationMembers: %v", err)
	}
	byID := map[uuid.UUID]models.OrganizationMember{}
	for _, m := range list {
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
	_, err := f.members.UpdateOrganizationMemberRole(f.adminCtx, testsetup.Caller(f.adminCtx), models.UpdateOrganizationMemberRoleInput{
		OrganizationID: f.org.ID, ActorID: f.member.ID, Role: models.OrganizationRoleOwner,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("admin promote to owner: want ErrInsufficientRole, got %v", err)
	}
	updatedMember, err := f.members.UpdateOrganizationMemberRole(f.adminCtx, testsetup.Caller(f.adminCtx), models.UpdateOrganizationMemberRoleInput{
		OrganizationID: f.org.ID, ActorID: f.member.ID, Role: models.OrganizationRoleAdmin,
	})
	if err != nil || updatedMember.Role != models.OrganizationRoleAdmin || updatedMember.Email == nil || *updatedMember.Email != "member-mm@trieoh.com" {
		t.Fatalf("admin promote member->admin: got (%+v, %v)", updatedMember, err)
	}
	_, err = f.members.UpdateOrganizationMemberRole(f.ownerCtx, testsetup.Caller(f.ownerCtx), models.UpdateOrganizationMemberRoleInput{
		OrganizationID: f.org.ID, ActorID: f.owner.ID, Role: models.OrganizationRoleAdmin,
	})
	if !errors.Is(err, errs.ErrCannotChangeOwnRole) {
		t.Fatalf("change own role: want ErrCannotChangeOwnRole, got %v", err)
	}

	err = f.members.LeaveOrganization(f.ownerCtx, testsetup.Caller(f.ownerCtx), f.org.ID)
	if !errors.Is(err, errs.ErrOwnerCannotLeaveOrg) {
		t.Fatalf("owner leave: want ErrOwnerCannotLeaveOrg, got %v", err)
	}
	err = f.members.LeaveOrganization(f.memberCtx, testsetup.Caller(f.memberCtx), f.org.ID)
	if err != nil {
		t.Fatalf("member leave: %v", err)
	}
	_, err = f.orgOps.GetOrganization(f.memberCtx, f.org.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("left member GetOrganization: want 404, got %v", err)
	}
}

func (f *orgMemberMgmtFixture) testTransferOwnership(t *testing.T) {
	childProj, err := f.projOps.CreateProject(f.ownerCtx, testsetup.Caller(f.ownerCtx), models.CreateProjectInput{
		OrganizationID: &f.org.ID, Name: "Org Child", BrandSlug: "orgchild",
	})
	if err != nil {
		t.Fatalf("CreateProject in org: %v", err)
	}
	transferred, err := f.orgOps.TransferOrganizationOwnership(f.ownerCtx, testsetup.Caller(f.ownerCtx), models.TransferOrganizationOwnershipInput{
		OrganizationID: f.org.ID, NewOwnerID: f.admin.ID,
	})
	if err != nil || transferred.OwnerID != f.admin.ID {
		t.Fatalf("TransferOrganizationOwnership: got (%+v, %v)", transferred, err)
	}
	newOwnerMember, err := f.db.GetOrganizationMember(f.ctx, db.GetOrganizationMemberParams{ActorID: f.admin.ID, OrganizationID: f.org.ID})
	if err != nil || newOwnerMember.Role != models.OrganizationRoleOwner {
		t.Fatalf("new owner org_members row: (%+v, %v)", newOwnerMember, err)
	}
	reloadedProj, err := f.db.GetProjectByID(f.ctx, childProj.ID)
	if err != nil || reloadedProj.OwnerID != f.admin.ID {
		t.Fatalf("child project owner_id not updated: (%+v, %v)", reloadedProj, err)
	}
}

func (f *orgMemberMgmtFixture) testSoftDelete(t *testing.T) {
	// Blocked while active project exists.
	err := f.orgOps.DeleteOrganization(f.adminCtx, testsetup.Caller(f.adminCtx), f.org.ID)
	if !errors.Is(err, errs.ErrOrgHasActiveProjects) {
		t.Fatalf("DeleteOrganization with active project: want ErrOrgHasActiveProjects, got %v", err)
	}
	entries, err := f.db.ListOrganizationAuditEntries(f.ctx, db.ListOrganizationAuditEntriesParams{OrganizationID: f.org.ID, Lim: 1})
	if err != nil || len(entries) != 1 || entries[0].Action != models.AuditOrganizationDeleted || entries[0].Outcome != models.AuditFailure {
		t.Fatalf("a refused delete isn't in the audit log: (%+v, %v)", entries, err)
	}

	orgProjects, err := f.projOps.ListProjects(f.adminCtx, testsetup.Caller(f.adminCtx), &f.org.ID)
	if err != nil || len(orgProjects) != 1 {
		t.Fatalf("expected 1 org project, got (%+v, %v)", orgProjects, err)
	}
	childProjID := orgProjects[0].ID

	inv, err := f.db.CreateInvitation(f.ctx, db.CreateInvitationParams{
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

	err = f.projOps.DeleteProject(f.adminCtx, testsetup.Caller(f.adminCtx), childProjID)
	if err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	err = f.orgOps.DeleteOrganization(f.adminCtx, testsetup.Caller(f.adminCtx), f.org.ID)
	if err != nil {
		t.Fatalf("DeleteOrganization after project deleted: %v", err)
	}

	invAfter, err := f.db.GetInvitationByID(f.ctx, inv.ID)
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
	mine, err := f.orgOps.ListMyOrganizations(f.adminCtx, testsetup.Caller(f.adminCtx))
	if err != nil || len(mine) != 0 {
		t.Fatalf("ListMyOrganizations after delete = (%+v, %v), want empty", mine, err)
	}

	// Handle is immediately released and reusable.
	reused, err := f.orgOps.CreateOrganization(f.adminCtx, testsetup.Caller(f.adminCtx), models.CreateOrganizationInput{
		Name: "Acme Reborn", Slug: "acme-org",
	})
	if err != nil || reused.Slug != "acme-org" || reused.ID == f.org.ID {
		t.Fatalf("reusing deleted org slug: (%+v, %v)", reused, err)
	}
}
