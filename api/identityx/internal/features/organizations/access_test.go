package organizations

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

const targetEmail = "target@trieoh.com"

type accessFixture struct {
	*testseed.World

	caller *models.Actor
	owner  *models.Actor
	target *models.Actor
	org    *models.Organization
	ops    *Operations
}

// newAccess seeds an org the caller holds callerRole in (or no membership when
// callerRole is empty), and a target actor (an org member with targetRole, or
// none when empty).
func newAccess(t *testing.T, callerRole, targetRole models.OrganizationRole) *accessFixture {
	t.Helper()
	w := testseed.New(t)
	f := &accessFixture{
		World: w, caller: w.Actor("caller@trieoh.com"), owner: w.Actor("owner@trieoh.com"), target: w.Actor(targetEmail),
		ops: New(Deps{DB: w.DB, Schemas: profileschemas.NewStore(w.DB), Authz: w.Authz, Audit: w.Audit, Tx: w.Tx}),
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

// newOwned is an org whose primary owner is the caller.
func newOwned(t *testing.T) *accessFixture {
	t.Helper()
	f := newAccess(t, models.OrganizationRoleOwner, "")
	f.Exec(`UPDATE organizations SET owner_id = $1 WHERE id = $2`, f.caller.ID, f.org.ID)
	return f
}

func (f *accessFixture) ctx() context.Context { return testseed.As(f.caller) }

func TestOrgAdminCannotRemoveAnAdmin(t *testing.T) {
	f := newAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleAdmin)

	err := f.ops.RemoveOrganizationMember(f.ctx(), testseed.Caller(f.ctx()), models.RemoveOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: targetEmail,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("expected insufficient role, got %v", err)
	}
}

func TestOrgMemberInsufficientRoleReturnsForbidden(t *testing.T) {
	f := newAccess(t, models.OrganizationRoleMember, "")

	err := f.ops.RemoveOrganizationMember(f.ctx(), testseed.Caller(f.ctx()), models.RemoveOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: targetEmail,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("RemoveOrganizationMember as member: expected insufficient role (403), got %v", err)
	}
}

func TestOrgNonMemberReturnsNotFoundConstantQuery(t *testing.T) {
	f := newAccess(t, "", "")

	_, err := f.ops.ListOrganizationMembers(f.ctx(), f.org.ID)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("ListOrganizationMembers as non-member: expected NotFound (404), got %v", err)
	}
	err = f.ops.RemoveOrganizationMember(f.ctx(), testseed.Caller(f.ctx()), models.RemoveOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: targetEmail,
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("RemoveOrganizationMember as non-member: expected NotFound (404), got %v", err)
	}

	// No one learns the org or the target exists: the answers are the same as
	// for an org that isn't there (TestNonExistentOrgReturnsNotFound).
}

func TestNonExistentOrgReturnsNotFound(t *testing.T) {
	f := newAccess(t, models.OrganizationRoleOwner, "")
	unknownOrg := uuid.New()

	_, err := f.ops.ListOrganizationMembers(f.ctx(), unknownOrg)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("ListOrganizationMembers on unknown org: expected NotFound (404), got %v", err)
	}
	err = f.ops.RemoveOrganizationMember(f.ctx(), testseed.Caller(f.ctx()), models.RemoveOrganizationMemberInput{
		OrganizationID: unknownOrg, ActorEmail: targetEmail,
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("RemoveOrganizationMember on unknown org: expected NotFound (404), got %v", err)
	}
}

func TestCreateOrganizationValidatesSlug(t *testing.T) {
	f := newAccess(t, "", "")

	_, err := f.ops.CreateOrganization(f.ctx(), testseed.Caller(f.ctx()), models.CreateOrganizationInput{
		Name: "My Org", Slug: "Bad Slug!",
	})
	if !errors.Is(err, errs.ErrInvalidHandleFormat) {
		t.Fatalf("invalid slug: expected ErrInvalidHandleFormat, got %v", err)
	}

	_, err = f.ops.CreateOrganization(f.ctx(), testseed.Caller(f.ctx()), models.CreateOrganizationInput{
		Name: "Admin Org", Slug: "admin",
	})
	if !errors.Is(err, errs.ErrHandleReserved) {
		t.Fatalf("reserved slug: expected ErrHandleReserved, got %v", err)
	}
}

func TestUpdateOrganizationMemberRoleHierarchy(t *testing.T) {
	t.Run("non-member returns 404", func(t *testing.T) {
		f := newAccess(t, "", "")
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testseed.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("want NotFound, got %v", err)
		}
	})

	t.Run("member returns 403", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleMember, models.OrganizationRoleMember)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testseed.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("cannot change own role", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleAdmin)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testseed.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.caller.ID, Role: models.OrganizationRoleMember,
		})
		if !errors.Is(err, errs.ErrCannotChangeOwnRole) {
			t.Fatalf("want ErrCannotChangeOwnRole, got %v", err)
		}
	})

	t.Run("cannot demote primary org owner", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, models.OrganizationRoleOwner)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testseed.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.owner.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, errs.ErrCannotDemoteOrgOwner) {
			t.Fatalf("want ErrCannotDemoteOrgOwner, got %v", err)
		}
	})

	t.Run("target not a member returns not-org-member", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleAdmin, "")
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testseed.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, errs.ErrNotOrgMember) {
			t.Fatalf("want ErrNotOrgMember, got %v", err)
		}
	})

	t.Run("admin cannot promote to owner", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleMember)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testseed.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleOwner,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("admin cannot change existing owner role", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleOwner)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testseed.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("admin can promote member to admin", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleMember)
		got, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), testseed.Caller(f.ctx()), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if err != nil || got.Role != models.OrganizationRoleAdmin {
			t.Fatalf("got (%+v, %v), want admin", got, err)
		}
		stored, err := f.DB.GetOrganizationMember(f.ctx(), sqlc.GetOrganizationMemberParams{ActorID: f.target.ID, OrganizationID: f.org.ID})
		if err != nil || stored.Role != models.OrganizationRoleAdmin {
			t.Fatalf("stored (%+v, %v), want admin", stored, err)
		}
	})
}

func TestLeaveTransferAndDeleteOrganizationGuards(t *testing.T) {
	t.Run("leave as non-member returns 404", func(t *testing.T) {
		f := newAccess(t, "", "")
		err := f.ops.LeaveOrganization(f.ctx(), testseed.Caller(f.ctx()), f.org.ID)
		if !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("want NotFound, got %v", err)
		}
	})

	t.Run("leave as primary owner refused", func(t *testing.T) {
		f := newOwned(t)
		err := f.ops.LeaveOrganization(f.ctx(), testseed.Caller(f.ctx()), f.org.ID)
		if !errors.Is(err, errs.ErrOwnerCannotLeaveOrg) {
			t.Fatalf("want ErrOwnerCannotLeaveOrg, got %v", err)
		}
	})

	t.Run("transfer by secondary owner refused", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, models.OrganizationRoleMember)
		_, err := f.ops.TransferOrganizationOwnership(f.ctx(), testseed.Caller(f.ctx()), models.TransferOrganizationOwnershipInput{
			OrganizationID: f.org.ID, NewOwnerID: f.target.ID,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("transfer to self refused", func(t *testing.T) {
		f := newOwned(t)
		_, err := f.ops.TransferOrganizationOwnership(f.ctx(), testseed.Caller(f.ctx()), models.TransferOrganizationOwnershipInput{
			OrganizationID: f.org.ID, NewOwnerID: f.caller.ID,
		})
		if !errors.Is(err, errs.ErrCannotTransferToSelf) {
			t.Fatalf("want ErrCannotTransferToSelf, got %v", err)
		}
	})

	t.Run("transfer to non-member refused", func(t *testing.T) {
		f := newOwned(t)
		_, err := f.ops.TransferOrganizationOwnership(f.ctx(), testseed.Caller(f.ctx()), models.TransferOrganizationOwnershipInput{
			OrganizationID: f.org.ID, NewOwnerID: f.target.ID,
		})
		if !errors.Is(err, errs.ErrNotOrgMember) {
			t.Fatalf("want ErrNotOrgMember, got %v", err)
		}
	})

	t.Run("delete by secondary owner refused", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, "")
		err := f.ops.DeleteOrganization(f.ctx(), testseed.Caller(f.ctx()), f.org.ID)
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})
}
