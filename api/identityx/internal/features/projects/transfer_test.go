package projects

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"IdentityX/gen/errs"
	"IdentityX/internal/rules/members"
	"IdentityX/internal/testsetup"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

const targetEmail = "target@trieoh.com"

// ownerFixture is a project the caller may hold a role on, and a target
// actor.
type ownerFixture struct {
	*testsetup.World

	ops     *Operations
	ctx     context.Context
	caller  *models.Actor
	owner   *models.Actor
	target  *models.Actor
	project *models.Project
}

func (f *ownerFixture) who() *models.Identity { return testsetup.Caller(f.ctx) }

func newFixture(t *testing.T) *ownerFixture {
	t.Helper()
	w := testsetup.New(t)
	f := &ownerFixture{
		World: w, ops: New(Deps{Members: members.New(w.DB, w.Authz), DB: w.DB, Authz: w.Authz, Audit: w.Audit}),
		caller: w.Actor("caller@trieoh.com"), owner: w.Actor("owner@trieoh.com"), target: w.Actor(targetEmail),
	}
	f.project = w.Project(f.owner, nil, "acmeapp")
	f.ctx = testsetup.As(f.caller)
	return f
}

// newWithRole seeds a personal project the caller holds callerRole on.
func newWithRole(t *testing.T, callerRole models.ProjectRole) *ownerFixture {
	t.Helper()
	f := newFixture(t)
	f.ProjectMember(f.project, f.caller, callerRole)
	return f
}

// newOwned seeds a personal project whose primary owner is the caller.
func newOwned(t *testing.T) *ownerFixture {
	t.Helper()
	f := newWithRole(t, models.ProjectRoleOwner)
	f.Exec(`UPDATE projects SET owner_id = $1 WHERE id = $2`, f.caller.ID, f.project.ID)
	return f
}

func TestTransferAndDeleteProjectGuards(t *testing.T) {
	t.Run("both or neither transfer targets rejected", func(t *testing.T) {
		f := newWithRole(t, models.ProjectRoleOwner)
		_, err := f.ops.TransferProject(f.ctx, f.who(), models.TransferProjectInput{ProjectID: f.project.ID})
		if !errors.Is(err, errs.ErrInvalidTransferTarget) {
			t.Fatalf("neither: want ErrInvalidTransferTarget, got %v", err)
		}
		_, err = f.ops.TransferProject(f.ctx, f.who(), models.TransferProjectInput{
			ProjectID: f.project.ID, TargetOrganizationID: new(uuid.New()), TargetActorID: &f.target.ID,
		})
		if !errors.Is(err, errs.ErrInvalidTransferTarget) {
			t.Fatalf("both: want ErrInvalidTransferTarget, got %v", err)
		}
	})

	t.Run("non-primary owner cannot transfer or delete project", func(t *testing.T) {
		f := newWithRole(t, models.ProjectRoleOwner)
		_, err := f.ops.TransferProject(f.ctx, f.who(), models.TransferProjectInput{
			ProjectID: f.project.ID, TargetActorID: &f.target.ID,
		})
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("transfer: want ErrInsufficientRole, got %v", err)
		}
		err = f.ops.DeleteProject(f.ctx, f.who(), f.project.ID)
		if !errors.Is(err, libauthz.ErrInsufficientRole) {
			t.Fatalf("delete: want ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("personal project transfer to self rejected", func(t *testing.T) {
		f := newOwned(t)
		_, err := f.ops.TransferProject(f.ctx, f.who(), models.TransferProjectInput{
			ProjectID: f.project.ID, TargetActorID: &f.caller.ID,
		})
		if !errors.Is(err, errs.ErrCannotTransferToSelf) {
			t.Fatalf("want ErrCannotTransferToSelf, got %v", err)
		}
	})
}
