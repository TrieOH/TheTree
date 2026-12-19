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
	})
	return f
}

func (f *accessFixture) ctx() context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: f.caller, Type: models.HumanActorType},
	})
}

func TestOrgAdminCannotGrantOwner(t *testing.T) {
	f := newAccess(t, models.OrganizationRoleAdmin, "")

	err := f.ops.AddOrganizationMember(f.ctx(), models.AddOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: "x@y.z", Role: models.OrganizationRoleOwner,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("org owner grant: expected insufficient role, got %v", err)
	}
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

	err := f.ops.AddOrganizationMember(f.ctx(), models.AddOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: "x@y.z", Role: models.OrganizationRoleMember,
	})
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("AddOrganizationMember as member: expected insufficient role (403), got %v", err)
	}

	err = f.ops.RemoveOrganizationMember(f.ctx(), models.RemoveOrganizationMemberInput{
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
	err = f.ops.AddOrganizationMember(f.ctx(), models.AddOrganizationMemberInput{
		OrganizationID: f.org.ID, ActorEmail: "x@y.z", Role: models.OrganizationRoleMember,
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("AddOrganizationMember as non-member: expected NotFound (404), got %v", err)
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
	err = f.ops.AddOrganizationMember(f.ctx(), models.AddOrganizationMemberInput{
		OrganizationID: unknownOrg, ActorEmail: "x@y.z", Role: models.OrganizationRoleMember,
	})
	if !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("AddOrganizationMember on unknown org: expected NotFound (404), got %v", err)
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
