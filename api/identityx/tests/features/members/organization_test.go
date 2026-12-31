package members_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/members"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/ops"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

const targetEmail = "target@trieoh.com"

type orgFixture struct {
	*testsetup.World

	caller *models.Actor
	owner  *models.Actor
	target *models.Actor
	org    *models.Organization
	ops    *members.Operations
}

// newOrgAccess seeds an org the caller holds callerRole in (or no membership when
// callerRole is empty), and a target actor (an org member with targetRole, or
// none when empty).
func newOrgAccess(t *testing.T, callerRole, targetRole models.OrganizationRole) *orgFixture {
	t.Helper()
	w := testsetup.New(t)
	f := &orgFixture{
		World: w, caller: w.Actor("caller@trieoh.com"), owner: w.Actor("owner@trieoh.com"), target: w.Actor(targetEmail),
		ops: members.New(members.Deps{DB: w.DB, Authz: w.Authz, Rules: ops.Members(w), Audit: w.Audit}),
	}
	f.org = w.Org(f.owner, "acme")
	if callerRole != "" {
		w.OrgMember(f.org, f.caller, callerRole)
	}
	if targetRole != "" {
		w.OrgMember(f.org, f.target, targetRole)
	}
	return f
}

// newOwnedOrg is an org whose primary owner is the caller.
func newOwnedOrg(t *testing.T) *orgFixture {
	t.Helper()
	f := newOrgAccess(t, models.OrganizationRoleOwner, "")
	f.Exec(`UPDATE organizations SET owner_id = $1 WHERE id = $2`, f.caller.ID, f.org.ID)
	return f
}

func (f *orgFixture) ctx() context.Context { return testsetup.As(f.caller) }

func TestOrgAdminCannotRemoveAnAdmin(t *testing.T) {
	f := newOrgAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleAdmin)

	err := f.ops.RemoveOrganizationMember(f.ctx(), testsetup.Caller(f.ctx()), models.RemoveOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: targetEmail,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("expected insufficient role, got %v", err)
	}
}

func TestOrgMemberInsufficientRoleReturnsForbidden(t *testing.T) {
	f := newOrgAccess(t, models.OrganizationRoleMember, "")

	err := f.ops.RemoveOrganizationMember(f.ctx(), testsetup.Caller(f.ctx()), models.RemoveOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: targetEmail,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("RemoveOrganizationMember as member: expected insufficient role (403), got %v", err)
	}
}

func TestOrgNonMemberReturnsNotFoundConstantQuery(t *testing.T) {
	f := newOrgAccess(t, "", "")

	_, err := f.ops.ListOrganizationMembers(f.ctx(), f.org.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("ListOrganizationMembers as non-member: expected NotFound (404), got %v", err)
	}
	err = f.ops.RemoveOrganizationMember(f.ctx(), testsetup.Caller(f.ctx()), models.RemoveOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: targetEmail,
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("RemoveOrganizationMember as non-member: expected NotFound (404), got %v", err)
	}

	// No one learns the org or the target exists: the answers are the same as
	// for an org that isn't there (TestNonExistentOrgReturnsNotFound).
}

func TestNonExistentOrgReturnsNotFound(t *testing.T) {
	f := newOrgAccess(t, models.OrganizationRoleOwner, "")
	unknownOrg := uuid.New()

	_, err := f.ops.ListOrganizationMembers(f.ctx(), unknownOrg)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("ListOrganizationMembers on unknown org: expected NotFound (404), got %v", err)
	}
	err = f.ops.RemoveOrganizationMember(f.ctx(), testsetup.Caller(f.ctx()), models.RemoveOrganizationMemberInput{
		OrganizationID: unknownOrg, ActorEmail: targetEmail,
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("RemoveOrganizationMember on unknown org: expected NotFound (404), got %v", err)
	}
}

func TestUpdateOrganizationMemberRoleHierarchy(t *testing.T) {
	t.Run("non-member returns 404", func(t *testing.T) {
		f := newOrgAccess(t, "", "")
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testsetup.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("want NotFound, got %v", err)
		}
	})

	t.Run("member returns 403", func(t *testing.T) {
		f := newOrgAccess(t, models.OrganizationRoleMember, models.OrganizationRoleMember)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testsetup.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("cannot change own role", func(t *testing.T) {
		f := newOrgAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleAdmin)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testsetup.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.caller.ID, Role: models.OrganizationRoleMember,
		})
		if !errors.Is(err, errs.ErrCannotChangeOwnRole) {
			t.Fatalf("want ErrCannotChangeOwnRole, got %v", err)
		}
	})

	t.Run("cannot demote primary org owner", func(t *testing.T) {
		f := newOrgAccess(t, models.OrganizationRoleOwner, models.OrganizationRoleOwner)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testsetup.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.owner.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, errs.ErrCannotDemoteOrgOwner) {
			t.Fatalf("want ErrCannotDemoteOrgOwner, got %v", err)
		}
	})

	t.Run("target not a member returns not-org-member", func(t *testing.T) {
		f := newOrgAccess(t, models.OrganizationRoleAdmin, "")
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testsetup.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, errs.ErrNotOrgMember) {
			t.Fatalf("want ErrNotOrgMember, got %v", err)
		}
	})

	t.Run("admin cannot promote to owner", func(t *testing.T) {
		f := newOrgAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleMember)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testsetup.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleOwner,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("admin cannot change existing owner role", func(t *testing.T) {
		f := newOrgAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleOwner)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testsetup.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("admin can promote member to admin", func(t *testing.T) {
		f := newOrgAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleMember)
		got, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testsetup.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if err != nil || got.Role != models.OrganizationRoleAdmin {
			t.Fatalf("got (%+v, %v), want admin", got, err)
		}
		stored, err := f.DB.GetOrganizationMember(f.ctx(), db.GetOrganizationMemberParams{ActorID: f.target.ID, OrganizationID: f.org.ID})
		if err != nil || stored.Role != models.OrganizationRoleAdmin {
			t.Fatalf("stored (%+v, %v), want admin", stored, err)
		}
	})
}

func TestLeaveOrganizationGuards(t *testing.T) {
	t.Run("leave as non-member returns 404", func(t *testing.T) {
		f := newOrgAccess(t, "", "")
		err := f.ops.LeaveOrganization(f.ctx(), testsetup.Caller(f.ctx()), f.org.ID)
		if !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("want NotFound, got %v", err)
		}
	})

	t.Run("leave as primary owner refused", func(t *testing.T) {
		f := newOwnedOrg(t)
		err := f.ops.LeaveOrganization(f.ctx(), testsetup.Caller(f.ctx()), f.org.ID)
		if !errors.Is(err, errs.ErrOwnerCannotLeaveOrg) {
			t.Fatalf("want ErrOwnerCannotLeaveOrg, got %v", err)
		}
	})
}
