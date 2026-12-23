package invitations

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/models"
	"IdentityX/ports"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

type unitFixture struct {
	caller   *models.Actor
	org      *models.Organization
	project  *models.Project
	invs     ports.InvitationRepo
	notifs   ports.NotificationRepo
	orgs     ports.OrganizationRepo
	projects ports.ProjectRepo
	actors   ports.ActorRepo
	profs    ports.ProfileRepo
	enq      libjobs.Enqueuer
	tx       database.TxRunner
	ops      *Operations
}

func newUnitFixture(t *testing.T, callerRole models.OrganizationRole) *unitFixture {
	t.Helper()
	ctrl := mock.NewMockController(t)
	callerEmail := new("admin@trieoh.com")
	now := new(time.Now())
	f := &unitFixture{
		caller:   &models.Actor{ID: uuid.New(), Email: callerEmail, VerifiedAt: now, Type: models.HumanActorType},
		org:      &models.Organization{ID: uuid.New(), OwnerID: uuid.New(), Name: "TrieOH"},
		project:  &models.Project{ID: uuid.New(), OwnerID: uuid.New(), Name: "Core App"},
		invs:     mock.Mock[ports.InvitationRepo](ctrl),
		notifs:   mock.Mock[ports.NotificationRepo](ctrl),
		orgs:     mock.Mock[ports.OrganizationRepo](ctrl),
		projects: mock.Mock[ports.ProjectRepo](ctrl),
		actors:   mock.Mock[ports.ActorRepo](ctrl),
		profs:    mock.Mock[ports.ProfileRepo](ctrl),
		enq:      mock.Mock[libjobs.Enqueuer](ctrl),
		tx:       mock.Mock[database.TxRunner](ctrl),
	}

	mock.When(f.actors.GetByID(mock.AnyContext(), mock.Equal(f.caller.ID))).ThenReturn(f.caller, nil)
	mock.When(f.orgs.GetByID(mock.AnyContext(), mock.Equal(f.org.ID))).ThenReturn(f.org, nil)
	mock.When(f.projects.GetByID(mock.AnyContext(), mock.Equal(f.project.ID))).ThenReturn(f.project, nil)
	mock.When(f.profs.Get(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil, database.ErrNotFound)
	mock.When(f.enq.Enqueue(mock.AnyContext(), mock.Any[libjobs.Job]())).ThenReturn(nil)
	mock.When(f.tx.WithinTx(mock.AnyContext(), mock.Any[func(context.Context) error]())).
		ThenAnswer(func(args []any) []any {
			ctx := args[0].(context.Context)
			fn := args[1].(func(context.Context) error)
			return []any{fn(ctx)}
		})

	if callerRole == "" {
		mock.When(f.orgs.GetRole(mock.AnyContext(), mock.Equal(f.caller.ID), mock.Any[uuid.UUID]())).
			ThenReturn(models.OrganizationRole(""), database.ErrNotFound)
	} else {
		mock.When(f.orgs.GetRole(mock.AnyContext(), mock.Equal(f.caller.ID), mock.Equal(f.org.ID))).
			ThenReturn(callerRole, nil)
		mock.When(f.orgs.GetRole(mock.AnyContext(), mock.Equal(f.caller.ID), mock.Any[uuid.UUID]())).
			ThenReturn(models.OrganizationRole(""), database.ErrNotFound)
	}

	f.ops = New(Deps{
		Invitations:   f.invs,
		Notifications: f.notifs,
		Orgs:          f.orgs,
		Projects:      f.projects,
		Actors:        f.actors,
		Profiles:      f.profs,
		Authz:         authz.New(f.orgs, f.projects, mock.Mock[ports.PlatformRolesRepo](ctrl)),
		Jobs:          f.enq,
		Tx:            f.tx,
		AppURL:        "https://app.trieoh.com",
		AppName:       "TrieOH",
	})
	return f
}

func (f *unitFixture) ctx() context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: f.caller.ID, Type: models.HumanActorType},
	})
}

func TestCreateInvitationAuthzAndGuards(t *testing.T) {
	t.Run("non-member gets 404 before touching org or actors", func(t *testing.T) {
		f := newUnitFixture(t, "")
		_, err := f.ops.CreateOrganizationInvitation(f.ctx(), models.CreateOrganizationInvitationInput{
			OrganizationID: f.org.ID, Email: "new@trieoh.com", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("want NotFound (404), got %v", err)
		}
		_, _ = mock.Verify(f.orgs, mock.Never()).GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())
		_, _ = mock.Verify(f.actors, mock.Never()).GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())
	})

	t.Run("member gets 403", func(t *testing.T) {
		f := newUnitFixture(t, models.OrganizationRoleMember)
		_, err := f.ops.CreateOrganizationInvitation(f.ctx(), models.CreateOrganizationInvitationInput{
			OrganizationID: f.org.ID, Email: "new@trieoh.com", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("admin cannot invite owner", func(t *testing.T) {
		f := newUnitFixture(t, models.OrganizationRoleAdmin)
		_, err := f.ops.CreateOrganizationInvitation(f.ctx(), models.CreateOrganizationInvitationInput{
			OrganizationID: f.org.ID, Email: "new@trieoh.com", Role: models.InvitationRoleOwner,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("cannot invite self", func(t *testing.T) {
		f := newUnitFixture(t, models.OrganizationRoleAdmin)
		_, err := f.ops.CreateOrganizationInvitation(f.ctx(), models.CreateOrganizationInvitationInput{
			OrganizationID: f.org.ID, Email: "  ADMIN@trieoh.com ", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, errs.ErrInviteSelf) {
			t.Fatalf("want ErrInviteSelf, got %v", err)
		}
	})

	t.Run("rejects existing member", func(t *testing.T) {
		f := newUnitFixture(t, models.OrganizationRoleAdmin)
		existing := &models.Actor{ID: uuid.New()}
		mock.When(f.actors.GetByEmail(mock.AnyContext(), mock.Equal("member@trieoh.com"), mock.Any[*uuid.UUID]())).
			ThenReturn(existing, nil)
		mock.When(f.orgs.GetMember(mock.AnyContext(), mock.Equal(existing.ID), mock.Equal(f.org.ID))).
			ThenReturn(&models.OrganizationMember{ActorID: existing.ID, Role: models.OrganizationRoleMember}, nil)

		_, err := f.ops.CreateOrganizationInvitation(f.ctx(), models.CreateOrganizationInvitationInput{
			OrganizationID: f.org.ID, Email: "member@trieoh.com", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, errs.ErrAlreadyOrgMember) {
			t.Fatalf("want ErrAlreadyOrgMember, got %v", err)
		}
	})

	t.Run("enforces pending cap", func(t *testing.T) {
		f := newUnitFixture(t, models.OrganizationRoleAdmin)
		mock.When(f.actors.GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())).
			ThenReturn(nil, database.ErrNotFound)
		mock.When(f.invs.CountActivePendingByOrganization(mock.AnyContext(), mock.Equal(f.org.ID))).
			ThenReturn(MaxPendingInvitations, nil)

		_, err := f.ops.CreateOrganizationInvitation(f.ctx(), models.CreateOrganizationInvitationInput{
			OrganizationID: f.org.ID, Email: "cap@trieoh.com", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, errs.ErrTooManyPendingInvitations) {
			t.Fatalf("want ErrTooManyPendingInvitations, got %v", err)
		}
	})
}

func TestAcceptInvitationValidationGuards(t *testing.T) {
	t.Run("unverified caller rejected", func(t *testing.T) {
		f := newUnitFixture(t, "")
		f.caller.VerifiedAt = nil
		inv := &models.Invitation{
			ID: uuid.New(), TargetKind: models.InvitationTargetKindOrganization,
			OrganizationID: &f.org.ID, Email: *f.caller.Email,
			Status: models.InvitationStatusPending, ExpiresAt: time.Now().Add(time.Hour),
		}
		mock.When(f.invs.GetByID(mock.AnyContext(), mock.Equal(inv.ID))).ThenReturn(inv, nil)

		_, err := f.ops.AcceptInvitation(f.ctx(), inv.ID)
		if !errors.Is(err, errs.ErrEmailNotVerified) {
			t.Fatalf("want ErrEmailNotVerified, got %v", err)
		}
	})

	t.Run("wrong email returns 404", func(t *testing.T) {
		f := newUnitFixture(t, "")
		inv := &models.Invitation{
			ID: uuid.New(), TargetKind: models.InvitationTargetKindOrganization,
			OrganizationID: &f.org.ID, Email: "other@trieoh.com",
			Status: models.InvitationStatusPending, ExpiresAt: time.Now().Add(time.Hour),
		}
		mock.When(f.invs.GetByID(mock.AnyContext(), mock.Equal(inv.ID))).ThenReturn(inv, nil)

		_, err := f.ops.AcceptInvitation(f.ctx(), inv.ID)
		if !errors.Is(err, errs.ErrInvitationNotFound) {
			t.Fatalf("want ErrInvitationNotFound, got %v", err)
		}
	})

	t.Run("expired invitation returns 410", func(t *testing.T) {
		f := newUnitFixture(t, "")
		inv := &models.Invitation{
			ID: uuid.New(), TargetKind: models.InvitationTargetKindOrganization,
			OrganizationID: &f.org.ID, Email: *f.caller.Email,
			Status: models.InvitationStatusPending, ExpiresAt: time.Now().Add(-time.Minute),
		}
		mock.When(f.invs.GetByID(mock.AnyContext(), mock.Equal(inv.ID))).ThenReturn(inv, nil)

		_, err := f.ops.AcceptInvitation(f.ctx(), inv.ID)
		if !errors.Is(err, errs.ErrInvitationExpired) {
			t.Fatalf("want ErrInvitationExpired, got %v", err)
		}
	})

	t.Run("non-pending invitation returns 409", func(t *testing.T) {
		f := newUnitFixture(t, "")
		inv := &models.Invitation{
			ID: uuid.New(), TargetKind: models.InvitationTargetKindOrganization,
			OrganizationID: &f.org.ID, Email: *f.caller.Email,
			Status: models.InvitationStatusRevoked, ExpiresAt: time.Now().Add(time.Hour),
		}
		mock.When(f.invs.GetByID(mock.AnyContext(), mock.Equal(inv.ID))).ThenReturn(inv, nil)

		_, err := f.ops.AcceptInvitation(f.ctx(), inv.ID)
		if !errors.Is(err, errs.ErrInvitationNotPending) {
			t.Fatalf("want ErrInvitationNotPending, got %v", err)
		}
	})
}

func newProjectUnitFixture(t *testing.T, callerProjectRole models.ProjectRole, callerOrgRole models.OrganizationRole, inOrg bool) *unitFixture {
	t.Helper()
	f := newUnitFixture(t, callerOrgRole)
	if inOrg {
		f.project.OrganizationID = &f.org.ID
	}
	if callerProjectRole == "" {
		mock.When(f.projects.GetRole(mock.AnyContext(), mock.Equal(f.caller.ID), mock.Equal(f.project.ID))).
			ThenReturn(models.ProjectRole(""), database.ErrNotFound)
	} else {
		mock.When(f.projects.GetRole(mock.AnyContext(), mock.Equal(f.caller.ID), mock.Equal(f.project.ID))).
			ThenReturn(callerProjectRole, nil)
	}
	return f
}

func TestCreateProjectInvitationAuthzAndGuards(t *testing.T) {
	t.Run("non-member gets 403 before touching actors", func(t *testing.T) {
		f := newProjectUnitFixture(t, "", "", false)
		_, err := f.ops.CreateProjectInvitation(f.ctx(), models.CreateProjectInvitationInput{
			ProjectID: f.project.ID, Email: "new@trieoh.com", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
		_, _ = mock.Verify(f.actors, mock.Never()).GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())
	})

	t.Run("member gets 403", func(t *testing.T) {
		f := newProjectUnitFixture(t, models.ProjectRoleMember, "", false)
		_, err := f.ops.CreateProjectInvitation(f.ctx(), models.CreateProjectInvitationInput{
			ProjectID: f.project.ID, Email: "new@trieoh.com", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("admin cannot invite owner", func(t *testing.T) {
		f := newProjectUnitFixture(t, models.ProjectRoleAdmin, "", false)
		_, err := f.ops.CreateProjectInvitation(f.ctx(), models.CreateProjectInvitationInput{
			ProjectID: f.project.ID, Email: "new@trieoh.com", Role: models.InvitationRoleOwner,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("org admin cannot invite project owner", func(t *testing.T) {
		f := newProjectUnitFixture(t, "", models.OrganizationRoleAdmin, true)
		_, err := f.ops.CreateProjectInvitation(f.ctx(), models.CreateProjectInvitationInput{
			ProjectID: f.project.ID, Email: "new@trieoh.com", Role: models.InvitationRoleOwner,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("cannot invite self", func(t *testing.T) {
		f := newProjectUnitFixture(t, models.ProjectRoleAdmin, "", false)
		_, err := f.ops.CreateProjectInvitation(f.ctx(), models.CreateProjectInvitationInput{
			ProjectID: f.project.ID, Email: "  ADMIN@trieoh.com ", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, errs.ErrInviteSelf) {
			t.Fatalf("want ErrInviteSelf, got %v", err)
		}
	})

	t.Run("rejects project owner", func(t *testing.T) {
		f := newProjectUnitFixture(t, models.ProjectRoleAdmin, "", false)
		owner := &models.Actor{ID: f.project.OwnerID}
		mock.When(f.actors.GetByEmail(mock.AnyContext(), mock.Equal("owner@trieoh.com"), mock.Any[*uuid.UUID]())).
			ThenReturn(owner, nil)

		_, err := f.ops.CreateProjectInvitation(f.ctx(), models.CreateProjectInvitationInput{
			ProjectID: f.project.ID, Email: "owner@trieoh.com", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, errs.ErrAlreadyProjectMember) {
			t.Fatalf("want ErrAlreadyProjectMember, got %v", err)
		}
	})

	t.Run("rejects existing direct project member", func(t *testing.T) {
		f := newProjectUnitFixture(t, models.ProjectRoleAdmin, "", false)
		existing := &models.Actor{ID: uuid.New()}
		mock.When(f.actors.GetByEmail(mock.AnyContext(), mock.Equal("member@trieoh.com"), mock.Any[*uuid.UUID]())).
			ThenReturn(existing, nil)
		mock.When(f.projects.GetMember(mock.AnyContext(), mock.Equal(existing.ID), mock.Equal(f.project.ID))).
			ThenReturn(&models.ProjectMember{ActorID: existing.ID, ProjectID: f.project.ID, Role: models.ProjectRoleMember}, nil)

		_, err := f.ops.CreateProjectInvitation(f.ctx(), models.CreateProjectInvitationInput{
			ProjectID: f.project.ID, Email: "member@trieoh.com", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, errs.ErrAlreadyProjectMember) {
			t.Fatalf("want ErrAlreadyProjectMember, got %v", err)
		}
	})

	t.Run("rejects org-inherited member", func(t *testing.T) {
		f := newProjectUnitFixture(t, "", models.OrganizationRoleAdmin, true)
		orgMember := &models.Actor{ID: uuid.New()}
		mock.When(f.actors.GetByEmail(mock.AnyContext(), mock.Equal("orgmem@trieoh.com"), mock.Any[*uuid.UUID]())).
			ThenReturn(orgMember, nil)
		mock.When(f.projects.GetMember(mock.AnyContext(), mock.Equal(orgMember.ID), mock.Equal(f.project.ID))).
			ThenReturn(nil, database.ErrNotFound)
		mock.When(f.orgs.GetMember(mock.AnyContext(), mock.Equal(orgMember.ID), mock.Equal(f.org.ID))).
			ThenReturn(&models.OrganizationMember{ActorID: orgMember.ID, OrganizationID: f.org.ID, Role: models.OrganizationRoleMember}, nil)

		_, err := f.ops.CreateProjectInvitation(f.ctx(), models.CreateProjectInvitationInput{
			ProjectID: f.project.ID, Email: "orgmem@trieoh.com", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, errs.ErrOrgMemberAlreadyInProject) {
			t.Fatalf("want ErrOrgMemberAlreadyInProject, got %v", err)
		}
	})

	t.Run("enforces pending cap", func(t *testing.T) {
		f := newProjectUnitFixture(t, models.ProjectRoleAdmin, "", false)
		mock.When(f.actors.GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())).
			ThenReturn(nil, database.ErrNotFound)
		mock.When(f.invs.CountActivePendingByProject(mock.AnyContext(), mock.Equal(f.project.ID))).
			ThenReturn(MaxPendingInvitations, nil)

		_, err := f.ops.CreateProjectInvitation(f.ctx(), models.CreateProjectInvitationInput{
			ProjectID: f.project.ID, Email: "cap@trieoh.com", Role: models.InvitationRoleMember,
		})
		if !errors.Is(err, errs.ErrTooManyPendingInvitations) {
			t.Fatalf("want ErrTooManyPendingInvitations, got %v", err)
		}
	})
}
