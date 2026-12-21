package organizations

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

type accessFixture struct {
	caller uuid.UUID
	target *models.Actor
	org    *models.Organization
	orgs   ports.OrganizationRepo
	actors ports.ActorRepo
	ops    *Operations
}

// newAccess wires an org the caller holds callerRole in (or no membership when
// callerRole is empty), and a target actor found by email (an org member with
// targetRole, or none when empty).
func newAccess(t *testing.T, callerRole, targetRole models.OrganizationRole) *accessFixture {
	t.Helper()
	ctrl := mock.NewMockController(t)
	f := &accessFixture{
		caller: uuid.New(),
		target: &models.Actor{ID: uuid.New()},
		orgs:   mock.Mock[ports.OrganizationRepo](ctrl),
		actors: mock.Mock[ports.ActorRepo](ctrl),
	}
	f.org = &models.Organization{ID: uuid.New(), OwnerID: uuid.New()}
	mock.When(f.actors.GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())).ThenReturn(f.target, nil)
	mock.When(f.orgs.GetByID(mock.AnyContext(), mock.Equal(f.org.ID))).ThenReturn(f.org, nil)
	if callerRole == "" {
		mock.When(f.orgs.GetRole(mock.AnyContext(), mock.Equal(f.caller), mock.Any[uuid.UUID]())).
			ThenReturn(models.OrganizationRole(""), database.ErrNotFound)
	} else {
		mock.When(f.orgs.GetRole(mock.AnyContext(), mock.Equal(f.caller), mock.Equal(f.org.ID))).ThenReturn(callerRole, nil)
		mock.When(f.orgs.GetRole(mock.AnyContext(), mock.Equal(f.caller), mock.Any[uuid.UUID]())).
			ThenReturn(models.OrganizationRole(""), database.ErrNotFound)
	}
	if targetRole == "" {
		mock.When(f.orgs.GetMember(mock.AnyContext(), mock.Equal(f.target.ID), mock.Equal(f.org.ID))).
			ThenReturn(nil, database.ErrNotFound)
	} else {
		mock.When(f.orgs.GetMember(mock.AnyContext(), mock.Equal(f.target.ID), mock.Equal(f.org.ID))).
			ThenReturn(&models.OrganizationMember{ActorID: f.target.ID, Role: targetRole}, nil)
	}
	f.ops = New(Deps{
		Actors: f.actors,
		Orgs:   f.orgs,
		Authz:  authz.New(f.orgs, mock.Mock[ports.ProjectRepo](ctrl), mock.Mock[ports.PlatformRolesRepo](ctrl)),
		Tx:     database.NoTx{},
	})
	return f
}

func (f *accessFixture) ctx() context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: f.caller, Type: models.HumanActorType},
	})
}

func TestOrgAdminCannotRemoveAnAdmin(t *testing.T) {
	f := newAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleAdmin)

	err := f.ops.RemoveOrganizationMember(f.ctx(), models.RemoveOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: "x@y.z",
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("expected insufficient role, got %v", err)
	}
}

func TestOrgMemberInsufficientRoleReturnsForbidden(t *testing.T) {
	f := newAccess(t, models.OrganizationRoleMember, "")

	err := f.ops.RemoveOrganizationMember(f.ctx(), models.RemoveOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: "x@y.z",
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
	err = f.ops.RemoveOrganizationMember(f.ctx(), models.RemoveOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: "x@y.z",
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("RemoveOrganizationMember as non-member: expected NotFound (404), got %v", err)
	}

	// Non-members must fail on CheckOrg before touching Orgs.GetByID or Actors.GetByEmail.
	_, _ = mock.Verify(f.orgs, mock.Never()).GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())
	_, _ = mock.Verify(f.actors, mock.Never()).GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())
}

func TestNonExistentOrgReturnsNotFound(t *testing.T) {
	f := newAccess(t, models.OrganizationRoleOwner, "")
	unknownOrg := uuid.New()

	_, err := f.ops.ListOrganizationMembers(f.ctx(), unknownOrg)
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("ListOrganizationMembers on unknown org: expected NotFound (404), got %v", err)
	}
	err = f.ops.RemoveOrganizationMember(f.ctx(), models.RemoveOrganizationMemberInput{
		OrganizationID: unknownOrg, ActorEmail: "x@y.z",
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("RemoveOrganizationMember on unknown org: expected NotFound (404), got %v", err)
	}
}

func TestCreateOrganizationValidatesSlug(t *testing.T) {
	f := newAccess(t, "", "")

	_, err := f.ops.CreateOrganization(f.ctx(), models.CreateOrganizationInput{
		Name: "My Org", Slug: "Bad Slug!",
	})
	if !errors.Is(err, errs.ErrInvalidHandleFormat) {
		t.Fatalf("invalid slug: expected ErrInvalidHandleFormat, got %v", err)
	}

	_, err = f.ops.CreateOrganization(f.ctx(), models.CreateOrganizationInput{
		Name: "Admin Org", Slug: "admin",
	})
	if !errors.Is(err, errs.ErrHandleReserved) {
		t.Fatalf("reserved slug: expected ErrHandleReserved, got %v", err)
	}
}

func TestUpdateOrganizationMemberRoleHierarchy(t *testing.T) {
	t.Run("non-member returns 404 without touching org or member", func(t *testing.T) {
		f := newAccess(t, "", "")
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("want NotFound, got %v", err)
		}
		_, _ = mock.Verify(f.orgs, mock.Never()).GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())
	})

	t.Run("member returns 403", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleMember, models.OrganizationRoleMember)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("cannot change own role", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleAdmin)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.caller, Role: models.OrganizationRoleMember,
		})
		if !errors.Is(err, errs.ErrCannotChangeOwnRole) {
			t.Fatalf("want ErrCannotChangeOwnRole, got %v", err)
		}
	})

	t.Run("cannot demote primary org owner", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, models.OrganizationRoleOwner)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.org.OwnerID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, errs.ErrCannotDemoteOrgOwner) {
			t.Fatalf("want ErrCannotDemoteOrgOwner, got %v", err)
		}
	})

	t.Run("target not a member returns not-org-member", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleAdmin, "")
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, errs.ErrNotOrgMember) {
			t.Fatalf("want ErrNotOrgMember, got %v", err)
		}
	})

	t.Run("admin cannot promote to owner", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleMember)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleOwner,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("admin cannot change existing owner role", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleOwner)
		_, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("admin can promote member to admin", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleAdmin, models.OrganizationRoleMember)
		want := &models.OrganizationMember{OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin}
		mock.When(f.orgs.UpdateMemberRole(mock.AnyContext(), mock.Equal(f.target.ID), mock.Equal(f.org.ID), mock.Equal(models.OrganizationRoleAdmin))).
			ThenReturn(want, nil)
		got, err := f.ops.UpdateOrganizationMemberRole(f.ctx(), models.UpdateOrganizationMemberRoleInput{
			OrganizationID: f.org.ID, ActorID: f.target.ID, Role: models.OrganizationRoleAdmin,
		})
		if err != nil || got.Role != models.OrganizationRoleAdmin {
			t.Fatalf("got (%+v, %v), want admin", got, err)
		}
	})
}

func TestLeaveTransferAndDeleteOrganizationGuards(t *testing.T) {
	t.Run("leave as non-member returns 404", func(t *testing.T) {
		f := newAccess(t, "", "")
		err := f.ops.LeaveOrganization(f.ctx(), f.org.ID)
		if !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("want NotFound, got %v", err)
		}
	})

	t.Run("leave as primary owner refused", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, "")
		f.org.OwnerID = f.caller
		err := f.ops.LeaveOrganization(f.ctx(), f.org.ID)
		if !errors.Is(err, errs.ErrOwnerCannotLeaveOrg) {
			t.Fatalf("want ErrOwnerCannotLeaveOrg, got %v", err)
		}
	})

	t.Run("transfer by secondary owner refused", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, models.OrganizationRoleMember)
		_, err := f.ops.TransferOrganizationOwnership(f.ctx(), models.TransferOrganizationOwnershipInput{
			OrganizationID: f.org.ID, NewOwnerID: f.target.ID,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("transfer to self refused", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, "")
		f.org.OwnerID = f.caller
		_, err := f.ops.TransferOrganizationOwnership(f.ctx(), models.TransferOrganizationOwnershipInput{
			OrganizationID: f.org.ID, NewOwnerID: f.caller,
		})
		if !errors.Is(err, errs.ErrCannotTransferToSelf) {
			t.Fatalf("want ErrCannotTransferToSelf, got %v", err)
		}
	})

	t.Run("transfer to non-member refused", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, "")
		f.org.OwnerID = f.caller
		_, err := f.ops.TransferOrganizationOwnership(f.ctx(), models.TransferOrganizationOwnershipInput{
			OrganizationID: f.org.ID, NewOwnerID: f.target.ID,
		})
		if !errors.Is(err, errs.ErrNotOrgMember) {
			t.Fatalf("want ErrNotOrgMember, got %v", err)
		}
	})

	t.Run("delete by secondary owner refused", func(t *testing.T) {
		f := newAccess(t, models.OrganizationRoleOwner, "")
		err := f.ops.DeleteOrganization(f.ctx(), f.org.ID)
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})
}
