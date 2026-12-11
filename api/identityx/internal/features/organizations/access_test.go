package organizations

import (
	"context"
	"errors"
	"testing"
	"uuid"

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
	ops    *Operations
}

// newAccess wires an org the caller holds callerRole in, and a target actor
// found by email (an org member with targetRole, or none when empty).
func newAccess(t *testing.T, callerRole, targetRole models.OrganizationRole) *accessFixture {
	t.Helper()
	ctrl := mock.NewMockController(t)
	f := &accessFixture{
		caller: uuid.New(),
		target: &models.Actor{ID: uuid.New()},
		orgs:   mock.Mock[ports.OrganizationRepo](ctrl),
	}
	f.org = &models.Organization{ID: uuid.New(), OwnerID: uuid.New()}
	actors := mock.Mock[ports.ActorRepo](ctrl)
	mock.When(actors.GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())).ThenReturn(f.target, nil)
	mock.When(f.orgs.GetByID(mock.AnyContext(), mock.Equal(f.org.ID))).ThenReturn(f.org, nil)
	mock.When(f.orgs.GetRole(mock.AnyContext(), mock.Equal(f.caller), mock.Equal(f.org.ID))).ThenReturn(callerRole, nil)
	if targetRole == "" {
		mock.When(f.orgs.GetMember(mock.AnyContext(), mock.Equal(f.target.ID), mock.Equal(f.org.ID))).
			ThenReturn(nil, database.ErrNotFound)
	} else {
		mock.When(f.orgs.GetMember(mock.AnyContext(), mock.Equal(f.target.ID), mock.Equal(f.org.ID))).
			ThenReturn(&models.OrganizationMember{ActorID: f.target.ID, Role: targetRole}, nil)
	}
	f.ops = New(Deps{
		Actors: actors,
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
