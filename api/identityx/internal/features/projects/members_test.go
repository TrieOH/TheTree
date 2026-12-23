package projects

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/models"
	"IdentityX/ports"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

// newMemberOps wires a project the caller holds callerRole on, and a target
// actor found by email.
func newMemberOps(t *testing.T, callerRole models.ProjectRole) (*Operations, ports.ProjectRepo, context.Context, *models.Project, *models.Actor) {
	t.Helper()
	ctrl := mock.NewMockController(t)
	caller := uuid.New()
	target := &models.Actor{ID: uuid.New()}
	project := &models.Project{ID: uuid.New(), OwnerID: uuid.New()}
	actors := mock.Mock[ports.ActorRepo](ctrl)
	projects := mock.Mock[ports.ProjectRepo](ctrl)
	mock.When(actors.GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())).ThenReturn(target, nil)
	mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(target.ID))).ThenReturn(target, nil)
	mock.When(projects.GetByID(mock.AnyContext(), mock.Equal(project.ID))).ThenReturn(project, nil)
	mock.When(projects.GetRole(mock.AnyContext(), mock.Equal(caller), mock.Equal(project.ID))).ThenReturn(callerRole, nil)
	ops := New(Deps{
		Projects: projects,
		Actors:   actors,
		Authz:    authz.New(mock.Mock[ports.OrganizationRepo](ctrl), projects, mock.Mock[ports.PlatformRolesRepo](ctrl)),
	})
	ctx := models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: caller, Type: models.HumanActorType},
	})
	return ops, projects, ctx, project, target
}

func TestProjectAdminCannotRemoveAnAdmin(t *testing.T) {
	ops, projects, ctx, project, target := newMemberOps(t, models.ProjectRoleAdmin)
	mock.When(projects.GetMember(mock.AnyContext(), mock.Equal(target.ID), mock.Equal(project.ID))).
		ThenReturn(&models.ProjectMember{ActorID: target.ID, Role: models.ProjectRoleAdmin}, nil)

	err := ops.RemoveProjectMember(ctx, models.RemoveProjectMemberInput{ProjectID: project.ID, ActorEmail: "x@y.z"})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("expected insufficient role, got %v", err)
	}
}

type orgProjectFixture struct {
	ops      *Operations
	projects ports.ProjectRepo
	orgs     ports.OrganizationRepo
	ctx      context.Context
	project  *models.Project
	target   *models.Actor
}

// newOrgProject wires a project inside an org. The caller holds callerOrgRole
// in the org (none when empty) and callerProjectRole directly on the project
// (none when empty); the target, found by email, holds targetOrgRole in the
// org (none when empty) and no row on the project.
func newOrgProject(t *testing.T, callerOrgRole models.OrganizationRole, callerProjectRole models.ProjectRole, targetOrgRole models.OrganizationRole) *orgProjectFixture {
	t.Helper()
	ctrl := mock.NewMockController(t)
	caller := uuid.New()
	orgID := uuid.New()
	f := &orgProjectFixture{
		projects: mock.Mock[ports.ProjectRepo](ctrl),
		orgs:     mock.Mock[ports.OrganizationRepo](ctrl),
		project:  &models.Project{ID: uuid.New(), OrganizationID: &orgID, OwnerID: uuid.New()},
		target:   &models.Actor{ID: uuid.New()},
	}
	actors := mock.Mock[ports.ActorRepo](ctrl)
	mock.When(actors.GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())).ThenReturn(f.target, nil)
	mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(f.target.ID))).ThenReturn(f.target, nil)
	mock.When(f.projects.GetByID(mock.AnyContext(), mock.Equal(f.project.ID))).ThenReturn(f.project, nil)
	mock.When(f.projects.GetMember(mock.AnyContext(), mock.Equal(f.target.ID), mock.Equal(f.project.ID))).
		ThenReturn(nil, database.ErrNotFound)

	if callerProjectRole == "" {
		mock.When(f.projects.GetRole(mock.AnyContext(), mock.Equal(caller), mock.Equal(f.project.ID))).
			ThenReturn(models.ProjectRole(""), database.ErrNotFound)
	} else {
		mock.When(f.projects.GetRole(mock.AnyContext(), mock.Equal(caller), mock.Equal(f.project.ID))).
			ThenReturn(callerProjectRole, nil)
	}
	if callerOrgRole == "" {
		mock.When(f.orgs.GetRole(mock.AnyContext(), mock.Equal(caller), mock.Equal(orgID))).
			ThenReturn(models.OrganizationRole(""), database.ErrNotFound)
	} else {
		mock.When(f.orgs.GetRole(mock.AnyContext(), mock.Equal(caller), mock.Equal(orgID))).
			ThenReturn(callerOrgRole, nil)
	}
	if targetOrgRole == "" {
		mock.When(f.orgs.GetMember(mock.AnyContext(), mock.Equal(f.target.ID), mock.Equal(orgID))).
			ThenReturn(nil, database.ErrNotFound)
	} else {
		mock.When(f.orgs.GetMember(mock.AnyContext(), mock.Equal(f.target.ID), mock.Equal(orgID))).
			ThenReturn(&models.OrganizationMember{ActorID: f.target.ID, OrganizationID: orgID, Role: targetOrgRole}, nil)
	}

	f.ops = New(Deps{
		Projects: f.projects,
		Orgs:     f.orgs,
		Actors:   actors,
		Authz:    authz.New(f.orgs, f.projects, mock.Mock[ports.PlatformRolesRepo](ctrl)),
	})
	f.ctx = models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: caller, Type: models.HumanActorType},
	})
	return f
}

// A project admin added directly manages the project's own members, but an
// org member's membership is the org's.
func TestProjectAdminCantRemoveOrgMember(t *testing.T) {
	f := newOrgProject(t, "", models.ProjectRoleAdmin, models.OrganizationRoleMember)

	err := f.ops.RemoveProjectMember(f.ctx, models.RemoveProjectMemberInput{ProjectID: f.project.ID, ActorEmail: "x@y.z"})
	if !errors.Is(err, errs.ErrRemoveOrgMemberFromProject) {
		t.Fatalf("expected remove org member from project, got %v", err)
	}
}

// An org project's members list its own rows and the org's members, marked
// inherited; a direct row wins over the org membership.
func TestOrgProjectMembersIncludeTheOrg(t *testing.T) {
	f := newOrgProject(t, models.OrganizationRoleMember, "", "")
	outsider, both, orgOnly := uuid.New(), uuid.New(), uuid.New()
	orgEmail, orgHandle, orgPfp := "org@example.com", "org-owner", "https://cdn.example.com/org.png"
	directEmail, directHandle := "direct@example.com", "direct-admin"
	mock.When(f.projects.ListMembers(mock.AnyContext(), mock.Equal(f.project.ID))).ThenReturn([]models.ProjectMember{
		{ProjectID: f.project.ID, ActorID: outsider, Role: models.ProjectRoleAdmin, Email: &directEmail, Handle: &directHandle},
		{ProjectID: f.project.ID, ActorID: both, Role: models.ProjectRoleMember},
	}, nil)
	mock.When(f.orgs.ListMembers(mock.AnyContext(), mock.Equal(*f.project.OrganizationID))).ThenReturn([]models.OrganizationMember{
		{ActorID: both, Role: models.OrganizationRoleAdmin},
		{ActorID: orgOnly, Role: models.OrganizationRoleOwner, Email: &orgEmail, Handle: &orgHandle, PfpURL: &orgPfp},
	}, nil)

	members, err := f.ops.ListProjectMembers(f.ctx, f.project.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	got := map[uuid.UUID]models.ProjectMember{}
	for _, m := range members {
		got[m.ActorID] = m
	}
	if len(members) != 3 {
		t.Fatalf("got %d members, want 3: %+v", len(members), members)
	}
	if m := got[outsider]; m.Inherited || m.Role != models.ProjectRoleAdmin || m.Email == nil || *m.Email != directEmail || m.Handle == nil || *m.Handle != directHandle {
		t.Fatalf("outsider = %+v, want a direct admin with email/handle", m)
	}
	if m := got[both]; m.Inherited || m.Role != models.ProjectRoleMember {
		t.Fatalf("direct row = %+v, want it to win over the org role", m)
	}
	if m := got[orgOnly]; !m.Inherited || m.Role != models.ProjectRoleOwner || m.Email == nil || *m.Email != orgEmail || m.Handle == nil || *m.Handle != orgHandle || m.PfpURL == nil || *m.PfpURL != orgPfp {
		t.Fatalf("org owner = %+v, want an inherited owner with email/handle/pfp", m)
	}
}

func TestUpdateProjectMemberRoleAndLeaveGuards(t *testing.T) {
	t.Run("cannot change own role", func(t *testing.T) {
		ops, _, ctx, project, _ := newMemberOps(t, models.ProjectRoleAdmin)
		ident, _ := models.RequireIdentity(ctx)
		_, err := ops.UpdateProjectMemberRole(ctx, models.UpdateProjectMemberRoleInput{
			ProjectID: project.ID, ActorID: ident.Sub.ID, Role: models.ProjectRoleMember,
		})
		if !errors.Is(err, errs.ErrCannotChangeOwnRole) {
			t.Fatalf("want ErrCannotChangeOwnRole, got %v", err)
		}
	})

	t.Run("cannot demote primary project owner", func(t *testing.T) {
		ops, _, ctx, project, _ := newMemberOps(t, models.ProjectRoleOwner)
		_, err := ops.UpdateProjectMemberRole(ctx, models.UpdateProjectMemberRoleInput{
			ProjectID: project.ID, ActorID: project.OwnerID, Role: models.ProjectRoleAdmin,
		})
		if !errors.Is(err, errs.ErrCannotDemoteProjectOwner) {
			t.Fatalf("want ErrCannotDemoteProjectOwner, got %v", err)
		}
	})

	t.Run("admin cannot promote to owner", func(t *testing.T) {
		ops, projects, ctx, project, target := newMemberOps(t, models.ProjectRoleAdmin)
		mock.When(projects.GetMember(mock.AnyContext(), mock.Equal(target.ID), mock.Equal(project.ID))).
			ThenReturn(&models.ProjectMember{ActorID: target.ID, Role: models.ProjectRoleMember}, nil)
		_, err := ops.UpdateProjectMemberRole(ctx, models.UpdateProjectMemberRoleInput{
			ProjectID: project.ID, ActorID: target.ID, Role: models.ProjectRoleOwner,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("non-direct member returns not-project-member", func(t *testing.T) {
		f := newOrgProject(t, models.OrganizationRoleOwner, "", models.OrganizationRoleMember)
		_, err := f.ops.UpdateProjectMemberRole(f.ctx, models.UpdateProjectMemberRoleInput{
			ProjectID: f.project.ID, ActorID: f.target.ID, Role: models.ProjectRoleAdmin,
		})
		if !errors.Is(err, errs.ErrNotProjectMember) {
			t.Fatalf("want ErrNotProjectMember, got %v", err)
		}
	})

	t.Run("primary owner cannot leave project", func(t *testing.T) {
		ops, _, ctx, project, _ := newMemberOps(t, models.ProjectRoleOwner)
		ident, _ := models.RequireIdentity(ctx)
		project.OwnerID = ident.Sub.ID
		err := ops.LeaveProject(ctx, project.ID)
		if !errors.Is(err, errs.ErrOwnerCannotLeaveProject) {
			t.Fatalf("want ErrOwnerCannotLeaveProject, got %v", err)
		}
	})

	t.Run("inherited-only org member cannot leave project", func(t *testing.T) {
		f := newOrgProject(t, models.OrganizationRoleMember, "", "")
		ident, _ := models.RequireIdentity(f.ctx)
		mock.When(f.projects.GetMember(mock.AnyContext(), mock.Equal(ident.Sub.ID), mock.Equal(f.project.ID))).
			ThenReturn(nil, database.ErrNotFound)
		err := f.ops.LeaveProject(f.ctx, f.project.ID)
		if !errors.Is(err, errs.ErrNotDirectProjectMember) {
			t.Fatalf("want ErrNotDirectProjectMember, got %v", err)
		}
	})
}

func TestTransferAndDeleteProjectGuards(t *testing.T) {
	t.Run("both or neither transfer targets rejected", func(t *testing.T) {
		ops, _, ctx, project, target := newMemberOps(t, models.ProjectRoleOwner)
		orgID := new(uuid.New())
		_, err := ops.TransferProject(ctx, models.TransferProjectInput{ProjectID: project.ID})
		if !errors.Is(err, errs.ErrInvalidTransferTarget) {
			t.Fatalf("neither: want ErrInvalidTransferTarget, got %v", err)
		}
		_, err = ops.TransferProject(ctx, models.TransferProjectInput{
			ProjectID: project.ID, TargetOrganizationID: orgID, TargetActorID: &target.ID,
		})
		if !errors.Is(err, errs.ErrInvalidTransferTarget) {
			t.Fatalf("both: want ErrInvalidTransferTarget, got %v", err)
		}
	})

	t.Run("non-primary owner cannot transfer or delete project", func(t *testing.T) {
		ops, _, ctx, project, target := newMemberOps(t, models.ProjectRoleOwner)
		_, err := ops.TransferProject(ctx, models.TransferProjectInput{
			ProjectID: project.ID, TargetActorID: &target.ID,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("transfer: want ErrInsufficientRole, got %v", err)
		}
		err = ops.DeleteProject(ctx, project.ID)
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("delete: want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("personal project transfer to self rejected", func(t *testing.T) {
		ops, _, ctx, project, _ := newMemberOps(t, models.ProjectRoleOwner)
		ident, _ := models.RequireIdentity(ctx)
		project.OwnerID = ident.Sub.ID
		_, err := ops.TransferProject(ctx, models.TransferProjectInput{
			ProjectID: project.ID, TargetActorID: &ident.Sub.ID,
		})
		if !errors.Is(err, errs.ErrCannotTransferToSelf) {
			t.Fatalf("want ErrCannotTransferToSelf, got %v", err)
		}
	})
}
