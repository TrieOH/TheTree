package organizations

import (
	"context"
	"errors"
	"testing"

	"IdentityX/gen/errs"
	"IdentityX/internal/rules/members"
	"IdentityX/internal/testsetup"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

const targetEmail = "target@trieoh.com"

type accessFixture struct {
	*testsetup.World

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
	w := testsetup.New(t)
	f := &accessFixture{
		World: w, caller: w.Actor("caller@trieoh.com"), owner: w.Actor("owner@trieoh.com"), target: w.Actor(targetEmail),
		ops: New(Deps{Members: members.New(w.DB, w.Authz), DB: w.DB, Authz: w.Authz, Audit: w.Audit}),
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

func (f *accessFixture) ctx() context.Context { return testsetup.As(f.caller) }

func TestCreateOrganizationValidatesSlug(t *testing.T) {
	f := newAccess(t, "", "")

	_, err := f.ops.CreateOrganization(f.ctx(), testsetup.Caller(f.ctx()), models.CreateOrganizationInput{
		Name: "My Org", Slug: "Bad Slug!",
	})
	if !errors.Is(err, errs.ErrInvalidHandleFormat) {
		t.Fatalf("invalid slug: expected ErrInvalidHandleFormat, got %v", err)
	}

	_, err = f.ops.CreateOrganization(f.ctx(), testsetup.Caller(f.ctx()), models.CreateOrganizationInput{
		Name: "Admin Org", Slug: "admin",
	})
	if !errors.Is(err, errs.ErrHandleReserved) {
		t.Fatalf("reserved slug: expected ErrHandleReserved, got %v", err)
	}
}

func TestTransferAndDeleteOrganizationGuards(t *testing.T) {
	t.Run("transfer by secondary owner refused", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, models.OrganizationRoleMember)
		_, err := f.ops.TransferOrganizationOwnership(f.ctx(), testsetup.Caller(f.ctx()), models.TransferOrganizationOwnershipInput{
			OrganizationID: f.org.ID, NewOwnerID: f.target.ID,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("transfer to self refused", func(t *testing.T) {
		f := newOwned(t)
		_, err := f.ops.TransferOrganizationOwnership(f.ctx(), testsetup.Caller(f.ctx()), models.TransferOrganizationOwnershipInput{
			OrganizationID: f.org.ID, NewOwnerID: f.caller.ID,
		})
		if !errors.Is(err, errs.ErrCannotTransferToSelf) {
			t.Fatalf("want ErrCannotTransferToSelf, got %v", err)
		}
	})

	t.Run("transfer to non-member refused", func(t *testing.T) {
		f := newOwned(t)
		_, err := f.ops.TransferOrganizationOwnership(f.ctx(), testsetup.Caller(f.ctx()), models.TransferOrganizationOwnershipInput{
			OrganizationID: f.org.ID, NewOwnerID: f.target.ID,
		})
		if !errors.Is(err, errs.ErrNotOrgMember) {
			t.Fatalf("want ErrNotOrgMember, got %v", err)
		}
	})

	t.Run("delete by secondary owner refused", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, "")
		err := f.ops.DeleteOrganization(f.ctx(), testsetup.Caller(f.ctx()), f.org.ID)
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})
}
