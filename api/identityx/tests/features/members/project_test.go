package members_test

import (
	"net/http"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

type projectFixture struct {
	*orgFixture

	project string // its path
}

// newProject is a project of the owner's, where a caller and a target have those
// roles.
func newProject(t *testing.T, caller, target models.InvitationRole) *projectFixture {
	t.Helper()
	f := &projectFixture{orgFixture: newOrg(t, nobody, nobody)}
	f.project = api.ProjectPath(f.Project(f.owner, nil, "acmeapp"), "")
	for who, role := range map[*api.Person]models.InvitationRole{f.caller: caller, f.target: target} {
		if role != nobody {
			f.Join(f.project, f.owner, who, role)
		}
	}
	return f
}

// newOrgProject is a project of an organization, where a caller and a target
// have those roles. Neither is in the project itself.
func newOrgProject(t *testing.T, caller, target models.InvitationRole) *projectFixture {
	t.Helper()
	f := &projectFixture{orgFixture: newOrg(t, caller, target)}
	f.project = api.ProjectPath(f.Project(f.owner, f.org, "acmeapp"), "")
	return f
}

func TestProjectAdminCannotRemoveAnAdmin(t *testing.T) {
	f := newProject(t, models.InvitationRoleAdmin, models.InvitationRoleAdmin)
	remove(f.caller, f.project, f.target).Problem(http.StatusForbidden, "insufficient-role")
}

// A project's admin manages the project's own members, but being one through
// the organization is up to the organization.
func TestProjectAdminCantRemoveOrgMember(t *testing.T) {
	f := newOrgProject(t, nobody, models.InvitationRoleMember)
	f.Join(f.project, f.owner, f.caller, models.InvitationRoleAdmin)
	remove(f.caller, f.project, f.target).Problem(http.StatusBadRequest, "remove-org-member-from-project")
}

// The members of an organization's project are its own and the organization's,
// marked inherited. Whoever is both is there once, with the higher role.
func TestOrgProjectMembersIncludeTheOrg(t *testing.T) {
	f := newOrgProject(t, models.InvitationRoleMember, nobody)
	outsider, both := f.Person("direct@example.com"), f.Person("both@example.com")
	const pfp = "https://cdn.example.com/org.png"
	profile(outsider, api.Object{"handle": "direct-admin"})
	profile(f.owner, api.Object{"handle": "org-owner", "pfp_url": pfp})
	f.Join(f.project, f.owner, outsider, models.InvitationRoleAdmin)
	f.Join(f.project, f.owner, both, models.InvitationRoleMember) // the organization can't be first
	f.Join(f.path, f.owner, both, models.InvitationRoleAdmin)

	list := f.caller.Call(http.MethodGet, f.project+"/members", nil).Read[struct{ Items []models.ProjectMember }](http.StatusOK).Items
	got := map[string]models.ProjectMember{}
	for _, m := range list {
		got[*m.Email] = m
	}
	// The outsider, both, the organization's owner, and the caller, a member of it.
	if len(list) != 4 {
		t.Fatalf("got %d members, want 4: %+v", len(list), list)
	}
	if m := got[*outsider.Email]; m.Inherited || m.Role != models.ProjectRoleAdmin || m.ActorID != outsider.ID || !is(m.Handle, "direct-admin") {
		t.Errorf("outsider = %+v, want an admin of the project's own", m)
	}
	if m := got[*both.Email]; m.Inherited || m.Role != models.ProjectRoleAdmin {
		t.Errorf("member of both = %+v, want their higher role, from the organization", m)
	}
	if m := got[*f.owner.Email]; !m.Inherited || m.Role != models.ProjectRoleOwner || !is(m.Handle, "org-owner") || !is(m.PfpURL, pfp) {
		t.Errorf("the organization's owner = %+v, want an inherited owner", m)
	}
}

func TestWhoChangesAProjectMembersRole(t *testing.T) {
	const member, admin, owner = models.InvitationRoleMember, models.InvitationRoleAdmin, models.InvitationRoleOwner

	t.Run("their own", func(t *testing.T) {
		f := newProject(t, admin, nobody)
		setRole(f.caller, f.project, f.caller, member).Problem(http.StatusBadRequest, "cannot-change-own-role")
	})
	t.Run("the project's owner's", func(t *testing.T) {
		f := newProject(t, owner, nobody)
		setRole(f.caller, f.project, f.owner, admin).Problem(http.StatusBadRequest, "cannot-demote-project-owner")
	})
	t.Run("an admin, to owner", func(t *testing.T) {
		f := newProject(t, admin, member)
		setRole(f.caller, f.project, f.target, owner).Problem(http.StatusForbidden, "insufficient-role")
	})
	t.Run("of a member through the organization", func(t *testing.T) {
		f := newOrgProject(t, owner, member)
		setRole(f.caller, f.project, f.target, admin).Problem(http.StatusBadRequest, "not-project-member")
	})
}

func TestLeavingAProject(t *testing.T) {
	f := newProject(t, nobody, nobody)
	leave(f.owner, f.project).Problem(http.StatusBadRequest, "owner-cannot-leave-project")

	f = newOrgProject(t, models.InvitationRoleMember, nobody)
	leave(f.caller, f.project).Problem(http.StatusBadRequest, "not-direct-project-member")
}
