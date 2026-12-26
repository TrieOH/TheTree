package projects

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

const targetEmail = "target@trieoh.com"

// memberFixture is a project the caller may hold a role on, and a target
// actor.
type memberFixture struct {
	*testseed.World

	ops     *Operations
	ctx     context.Context
	caller  *models.Actor
	owner   *models.Actor
	target  *models.Actor
	org     *models.Organization // nil for a personal project
	project *models.Project
}

func (f *memberFixture) who() *models.Identity { return testseed.Caller(f.ctx) }

func newFixture(t *testing.T, inOrg bool) *memberFixture {
	t.Helper()
	w := testseed.New(t)
	f := &memberFixture{
		World: w, ops: New(Deps{DB: w.DB, Authz: w.Authz, Audit: w.Audit}),
		caller: w.Actor("caller@trieoh.com"), owner: w.Actor("owner@trieoh.com"), target: w.Actor(targetEmail),
	}
	if inOrg {
		f.org = w.Org(f.owner, "acme")
	}
	f.project = w.Project(f.owner, f.org, "acmeapp")
	f.ctx = testseed.As(f.caller)
	return f
}

// newMemberOps seeds a personal project the caller holds callerRole on.
func newMemberOps(t *testing.T, callerRole models.ProjectRole) *memberFixture {
	t.Helper()
	f := newFixture(t, false)
	f.ProjectMember(f.project, f.caller, callerRole)
	return f
}

// newOwned seeds a personal project whose primary owner is the caller.
func newOwned(t *testing.T) *memberFixture {
	t.Helper()
	f := newMemberOps(t, models.ProjectRoleOwner)
	f.Exec(`UPDATE projects SET owner_id = $1 WHERE id = $2`, f.caller.ID, f.project.ID)
	return f
}

// newOrgProject seeds a project inside an org. The caller holds callerOrgRole
// in the org (none when empty) and callerProjectRole directly on the project
// (none when empty); the target holds targetOrgRole in the org (none when
// empty) and no row on the project.
func newOrgProject(t *testing.T, callerOrgRole models.OrganizationRole, callerProjectRole models.ProjectRole, targetOrgRole models.OrganizationRole) *memberFixture {
	t.Helper()
	f := newFixture(t, true)
	if callerProjectRole != "" {
		f.ProjectMember(f.project, f.caller, callerProjectRole)
	}
	if callerOrgRole != "" {
		f.OrgMember(f.org, f.caller, callerOrgRole)
	}
	if targetOrgRole != "" {
		f.OrgMember(f.org, f.target, targetOrgRole)
	}
	return f
}

func TestProjectAdminCannotRemoveAnAdmin(t *testing.T) {
	f := newMemberOps(t, models.ProjectRoleAdmin)
	f.ProjectMember(f.project, f.target, models.ProjectRoleAdmin)

	err := f.ops.RemoveProjectMember(f.ctx, f.who(), models.RemoveProjectMemberInput{ProjectID: f.project.ID, ActorEmail: targetEmail})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("expected insufficient role, got %v", err)
	}
}

// A project admin added directly manages the project's own members, but an
// org member's membership is the org's.
func TestProjectAdminCantRemoveOrgMember(t *testing.T) {
	f := newOrgProject(t, "", models.ProjectRoleAdmin, models.OrganizationRoleMember)

	err := f.ops.RemoveProjectMember(f.ctx, f.who(), models.RemoveProjectMemberInput{ProjectID: f.project.ID, ActorEmail: targetEmail})
	if !errors.Is(err, errs.ErrRemoveOrgMemberFromProject) {
		t.Fatalf("expected remove org member from project, got %v", err)
	}
}

// An org project's members list its own rows and the org's members, marked
// inherited; whoever has both is listed once, with the higher role.
func TestOrgProjectMembersIncludeTheOrg(t *testing.T) {
	f := newOrgProject(t, models.OrganizationRoleMember, "", "")
	outsider, both := f.Actor("direct@example.com"), f.Actor("both@example.com")
	profile := func(actor *models.Actor, handle string, pfp *string) {
		t.Helper()
		_, err := f.DB.UpsertActorProfile(f.ctx, sqlc.UpsertActorProfileParams{
			ActorID: &actor.ID, Handle: &handle, PfpUrl: pfp, Profile: json.RawMessage(`{}`), SchemaVersion: 1,
		})
		if err != nil {
			t.Fatalf("profile of %s: %v", handle, err)
		}
	}
	const orgPfp = "https://cdn.example.com/org.png"
	profile(outsider, "direct-admin", nil)
	profile(f.owner, "org-owner", new(orgPfp))
	f.ProjectMember(f.project, outsider, models.ProjectRoleAdmin)
	f.ProjectMember(f.project, both, models.ProjectRoleMember)
	f.OrgMember(f.org, both, models.OrganizationRoleAdmin)

	members, err := f.ops.ListProjectMembers(f.ctx, f.project.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	got := map[uuid.UUID]models.ProjectMember{}
	for _, m := range members {
		got[m.ActorID] = m
	}
	// The outsider, both, the org's owner, and the caller, a member of the org.
	if len(members) != 4 {
		t.Fatalf("got %d members, want 4: %+v", len(members), members)
	}
	is := func(s *string, want string) bool { return s != nil && *s == want }
	if m := got[outsider.ID]; m.Inherited || m.Role != models.ProjectRoleAdmin || !is(m.Email, "direct@example.com") || !is(m.Handle, "direct-admin") {
		t.Fatalf("outsider = %+v, want a direct admin with email/handle", m)
	}
	if m := got[both.ID]; m.Inherited || m.Role != models.ProjectRoleAdmin {
		t.Fatalf("member of both = %+v, want their higher role, from the org", m)
	}
	if m := got[f.owner.ID]; !m.Inherited || m.Role != models.ProjectRoleOwner || !is(m.Email, "owner@trieoh.com") || !is(m.Handle, "org-owner") || !is(m.PfpURL, orgPfp) {
		t.Fatalf("org owner = %+v, want an inherited owner with email/handle/pfp", m)
	}
}

func TestUpdateProjectMemberRoleAndLeaveGuards(t *testing.T) {
	update := func(f *memberFixture, actor *models.Actor, role models.ProjectRole) error {
		_, err := f.ops.UpdateProjectMemberRole(f.ctx, f.who(), models.UpdateProjectMemberRoleInput{
			ProjectID: f.project.ID, ActorID: actor.ID, Role: role,
		})
		return err
	}

	t.Run("cannot change own role", func(t *testing.T) {
		f := newMemberOps(t, models.ProjectRoleAdmin)
		err := update(f, f.caller, models.ProjectRoleMember)
		if !errors.Is(err, errs.ErrCannotChangeOwnRole) {
			t.Fatalf("want ErrCannotChangeOwnRole, got %v", err)
		}
	})

	t.Run("cannot demote primary project owner", func(t *testing.T) {
		f := newMemberOps(t, models.ProjectRoleOwner)
		err := update(f, f.owner, models.ProjectRoleAdmin)
		if !errors.Is(err, errs.ErrCannotDemoteProjectOwner) {
			t.Fatalf("want ErrCannotDemoteProjectOwner, got %v", err)
		}
	})

	t.Run("admin cannot promote to owner", func(t *testing.T) {
		f := newMemberOps(t, models.ProjectRoleAdmin)
		f.ProjectMember(f.project, f.target, models.ProjectRoleMember)
		err := update(f, f.target, models.ProjectRoleOwner)
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("non-direct member returns not-project-member", func(t *testing.T) {
		f := newOrgProject(t, models.OrganizationRoleOwner, "", models.OrganizationRoleMember)
		err := update(f, f.target, models.ProjectRoleAdmin)
		if !errors.Is(err, errs.ErrNotProjectMember) {
			t.Fatalf("want ErrNotProjectMember, got %v", err)
		}
	})

	t.Run("primary owner cannot leave project", func(t *testing.T) {
		f := newOwned(t)
		err := f.ops.LeaveProject(f.ctx, f.who(), f.project.ID)
		if !errors.Is(err, errs.ErrOwnerCannotLeaveProject) {
			t.Fatalf("want ErrOwnerCannotLeaveProject, got %v", err)
		}
	})

	t.Run("inherited-only org member cannot leave project", func(t *testing.T) {
		f := newOrgProject(t, models.OrganizationRoleMember, "", "")
		err := f.ops.LeaveProject(f.ctx, f.who(), f.project.ID)
		if !errors.Is(err, errs.ErrNotDirectProjectMember) {
			t.Fatalf("want ErrNotDirectProjectMember, got %v", err)
		}
	})
}

func TestTransferAndDeleteProjectGuards(t *testing.T) {
	t.Run("both or neither transfer targets rejected", func(t *testing.T) {
		f := newMemberOps(t, models.ProjectRoleOwner)
		_, err := f.ops.TransferProject(f.ctx, f.who(), models.TransferProjectInput{ProjectID: f.project.ID})
		if !errors.Is(err, errs.ErrInvalidTransferTarget) {
			t.Fatalf("neither: want ErrInvalidTransferTarget, got %v", err)
		}
		_, err = f.ops.TransferProject(f.ctx, f.who(), models.TransferProjectInput{
			ProjectID: f.project.ID, TargetOrganizationID: new(uuid.New()), TargetActorID: &f.target.ID,
		})
		if !errors.Is(err, errs.ErrInvalidTransferTarget) {
			t.Fatalf("both: want ErrInvalidTransferTarget, got %v", err)
		}
	})

	t.Run("non-primary owner cannot transfer or delete project", func(t *testing.T) {
		f := newMemberOps(t, models.ProjectRoleOwner)
		_, err := f.ops.TransferProject(f.ctx, f.who(), models.TransferProjectInput{
			ProjectID: f.project.ID, TargetActorID: &f.target.ID,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("transfer: want ErrInsufficientRole, got %v", err)
		}
		err = f.ops.DeleteProject(f.ctx, f.who(), f.project.ID)
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("delete: want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("personal project transfer to self rejected", func(t *testing.T) {
		f := newOwned(t)
		_, err := f.ops.TransferProject(f.ctx, f.who(), models.TransferProjectInput{
			ProjectID: f.project.ID, TargetActorID: &f.caller.ID,
		})
		if !errors.Is(err, errs.ErrCannotTransferToSelf) {
			t.Fatalf("want ErrCannotTransferToSelf, got %v", err)
		}
	})
}
