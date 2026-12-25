package invitations

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TrieOH/ts/kit/values"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

const newEmail = "new@trieoh.com"

// guardFixture is an organization and a project, their owner, and a caller
// who may hold a role in either.
type guardFixture struct {
	*testseed.World

	caller  *models.Actor
	owner   *models.Actor
	org     *models.Organization
	project *models.Project
	ops     *Operations
	ctx     context.Context
}

// newGuardFixture seeds an organization the caller holds orgRole in, and a
// project they hold projectRole on (none when empty). inOrg puts the project
// in the organization.
func newGuardFixture(t *testing.T, orgRole models.OrganizationRole, projectRole models.ProjectRole, inOrg bool) *guardFixture {
	t.Helper()
	w := testseed.New(t)
	enq := mock.Mock[libjobs.Enqueuer](mock.NewMockController(t))
	mock.When(enq.Enqueue(mock.AnyContext(), mock.Any[libjobs.Job]())).ThenReturn(nil)

	f := &guardFixture{World: w, caller: w.Actor("admin@trieoh.com", testseed.Verified), owner: w.Actor("owner@trieoh.com", testseed.Verified)}
	f.org = w.Org(f.owner, "trieoh")
	if inOrg {
		f.project = w.Project(f.owner, f.org, "coreapp")
	} else {
		f.project = w.Project(f.owner, nil, "coreapp")
	}
	if orgRole != "" {
		w.OrgMember(f.org, f.caller, orgRole)
	}
	if projectRole != "" {
		w.ProjectMember(f.project, f.caller, projectRole)
	}
	f.ops = New(Deps{DB: w.DB, Authz: w.Authz, Audit: w.Audit, Jobs: enq, AppURL: "https://app.trieoh.com", AppName: "TrieOH"})
	f.ctx = testseed.As(f.caller)
	return f
}

func (f *guardFixture) inviteToOrg(email string, role models.InvitationRole) error {
	_, err := f.ops.CreateOrganizationInvitation(f.ctx, testseed.Caller(f.ctx), models.CreateOrganizationInvitationInput{
		OrganizationID: f.org.ID, Email: values.Email(email), Role: role,
	})
	return err
}

func (f *guardFixture) inviteToProject(email string, role models.InvitationRole) error {
	_, err := f.ops.CreateProjectInvitation(f.ctx, testseed.Caller(f.ctx), models.CreateProjectInvitationInput{
		ProjectID: f.project.ID, Email: values.Email(email), Role: role,
	})
	return err
}

func TestCreateInvitationAuthzAndGuards(t *testing.T) {
	t.Run("non-member gets 404", func(t *testing.T) {
		f := newGuardFixture(t, "", "", false)
		// The caller's own address would be refused next: the role comes first.
		for _, email := range []string{newEmail, "admin@trieoh.com"} {
			err := f.inviteToOrg(email, models.InvitationRoleMember)
			if !errors.Is(err, database.ErrNotFound) {
				t.Fatalf("want NotFound (404), got %v", err)
			}
		}
	})

	t.Run("member gets 403", func(t *testing.T) {
		f := newGuardFixture(t, models.OrganizationRoleMember, "", false)
		err := f.inviteToOrg(newEmail, models.InvitationRoleMember)
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("admin cannot invite owner", func(t *testing.T) {
		f := newGuardFixture(t, models.OrganizationRoleAdmin, "", false)
		err := f.inviteToOrg(newEmail, models.InvitationRoleOwner)
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("cannot invite self", func(t *testing.T) {
		f := newGuardFixture(t, models.OrganizationRoleAdmin, "", false)
		err := f.inviteToOrg("  ADMIN@trieoh.com ", models.InvitationRoleMember)
		if !errors.Is(err, errs.ErrInviteSelf) {
			t.Fatalf("want ErrInviteSelf, got %v", err)
		}
	})

	t.Run("rejects existing member", func(t *testing.T) {
		f := newGuardFixture(t, models.OrganizationRoleAdmin, "", false)
		f.OrgMember(f.org, f.Actor("member@trieoh.com"), models.OrganizationRoleMember)
		err := f.inviteToOrg("member@trieoh.com", models.InvitationRoleMember)
		if !errors.Is(err, errs.ErrAlreadyOrgMember) {
			t.Fatalf("want ErrAlreadyOrgMember, got %v", err)
		}
	})

	t.Run("enforces pending cap", func(t *testing.T) {
		f := newGuardFixture(t, models.OrganizationRoleAdmin, "", false)
		f.ops.MaxPending = 1
		err := f.inviteToOrg(newEmail, models.InvitationRoleMember)
		if err != nil {
			t.Fatalf("the invitation under the cap: %v", err)
		}
		err = f.inviteToOrg("cap@trieoh.com", models.InvitationRoleMember)
		if !errors.Is(err, errs.ErrTooManyPendingInvitations) {
			t.Fatalf("want ErrTooManyPendingInvitations, got %v", err)
		}
	})
}

func TestAcceptInvitationValidationGuards(t *testing.T) {
	// accept has the caller accept an invitation sent to email, which may
	// have been revoked.
	accept := func(t *testing.T, f *guardFixture, email string, expires time.Duration, revoked bool) error {
		t.Helper()
		inv, err := f.DB.CreateInvitation(context.Background(), sqlc.CreateInvitationParams{
			TargetKind: models.InvitationTargetKindOrganization, OrganizationID: &f.org.ID, Email: email,
			Role: models.InvitationRoleMember, InvitedBy: f.owner.ID, TokenHash: "hash", ExpiresAt: time.Now().Add(expires),
		})
		if err != nil {
			t.Fatalf("seed invitation: %v", err)
		}
		if revoked {
			err = f.DB.RevokeInvitation(context.Background(), inv.ID)
			if err != nil {
				t.Fatalf("revoke: %v", err)
			}
		}
		_, err = f.ops.AcceptInvitation(f.ctx, testseed.Caller(f.ctx), inv.ID)
		return err
	}

	t.Run("unverified caller rejected", func(t *testing.T) {
		f := newGuardFixture(t, "", "", false)
		f.Exec(`UPDATE actors SET verified_at = NULL WHERE id = $1`, f.caller.ID)
		err := accept(t, f, *f.caller.Email, time.Hour, false)
		if !errors.Is(err, errs.ErrEmailNotVerified) {
			t.Fatalf("want ErrEmailNotVerified, got %v", err)
		}
	})

	t.Run("wrong email returns 404", func(t *testing.T) {
		f := newGuardFixture(t, "", "", false)
		err := accept(t, f, "other@trieoh.com", time.Hour, false)
		if !errors.Is(err, errs.ErrInvitationNotFound) {
			t.Fatalf("want ErrInvitationNotFound, got %v", err)
		}
	})

	t.Run("expired invitation returns 410", func(t *testing.T) {
		f := newGuardFixture(t, "", "", false)
		err := accept(t, f, *f.caller.Email, -time.Minute, false)
		if !errors.Is(err, errs.ErrInvitationExpired) {
			t.Fatalf("want ErrInvitationExpired, got %v", err)
		}
	})

	t.Run("non-pending invitation returns 409", func(t *testing.T) {
		f := newGuardFixture(t, "", "", false)
		err := accept(t, f, *f.caller.Email, time.Hour, true)
		if !errors.Is(err, errs.ErrInvitationNotPending) {
			t.Fatalf("want ErrInvitationNotPending, got %v", err)
		}
	})
}

func TestCreateProjectInvitationAuthzAndGuards(t *testing.T) {
	refused := func(t *testing.T, f *guardFixture, email string, role models.InvitationRole, want error) {
		t.Helper()
		err := f.inviteToProject(email, role)
		if !errors.Is(err, want) {
			t.Fatalf("want %v, got %v", want, err)
		}
	}

	t.Run("non-member gets 403", func(t *testing.T) {
		f := newGuardFixture(t, "", "", false)
		refused(t, f, newEmail, models.InvitationRoleMember, libauthz.ErrInsufficientRole)
		// The caller's own address would be refused next: the role comes first.
		refused(t, f, "admin@trieoh.com", models.InvitationRoleMember, libauthz.ErrInsufficientRole)
	})

	t.Run("member gets 403", func(t *testing.T) {
		f := newGuardFixture(t, "", models.ProjectRoleMember, false)
		refused(t, f, newEmail, models.InvitationRoleMember, libauthz.ErrInsufficientRole)
	})

	t.Run("admin cannot invite owner", func(t *testing.T) {
		f := newGuardFixture(t, "", models.ProjectRoleAdmin, false)
		refused(t, f, newEmail, models.InvitationRoleOwner, libauthz.ErrInsufficientRole)
	})

	t.Run("org admin cannot invite project owner", func(t *testing.T) {
		f := newGuardFixture(t, models.OrganizationRoleAdmin, "", true)
		refused(t, f, newEmail, models.InvitationRoleOwner, libauthz.ErrInsufficientRole)
	})

	t.Run("cannot invite self", func(t *testing.T) {
		f := newGuardFixture(t, "", models.ProjectRoleAdmin, false)
		refused(t, f, "  ADMIN@trieoh.com ", models.InvitationRoleMember, errs.ErrInviteSelf)
	})

	t.Run("rejects project owner", func(t *testing.T) {
		f := newGuardFixture(t, "", models.ProjectRoleAdmin, false)
		refused(t, f, "owner@trieoh.com", models.InvitationRoleMember, errs.ErrAlreadyProjectMember)
	})

	t.Run("rejects existing direct project member", func(t *testing.T) {
		f := newGuardFixture(t, "", models.ProjectRoleAdmin, false)
		f.ProjectMember(f.project, f.Actor("member@trieoh.com"), models.ProjectRoleMember)
		refused(t, f, "member@trieoh.com", models.InvitationRoleMember, errs.ErrAlreadyProjectMember)
	})

	t.Run("rejects org-inherited member", func(t *testing.T) {
		f := newGuardFixture(t, models.OrganizationRoleAdmin, "", true)
		f.OrgMember(f.org, f.Actor("orgmem@trieoh.com"), models.OrganizationRoleMember)
		refused(t, f, "orgmem@trieoh.com", models.InvitationRoleMember, errs.ErrOrgMemberAlreadyInProject)
	})

	t.Run("enforces pending cap", func(t *testing.T) {
		f := newGuardFixture(t, "", models.ProjectRoleAdmin, false)
		f.ops.MaxPending = 1
		err := f.inviteToProject(newEmail, models.InvitationRoleMember)
		if err != nil {
			t.Fatalf("the invitation under the cap: %v", err)
		}
		refused(t, f, "cap@trieoh.com", models.InvitationRoleMember, errs.ErrTooManyPendingInvitations)
	})
}
