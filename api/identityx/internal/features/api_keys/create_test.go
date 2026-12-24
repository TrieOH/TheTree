package api_keys

import (
	"context"
	"errors"
	"testing"

	"IdentityX/errs"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

// fixture is a project, and the operations as a caller who may hold a role
// on it.
type fixture struct {
	*testseed.World

	ops     *Operations
	project *models.Project
	caller  *models.Actor
	ctx     context.Context
}

// newFixture seeds a project with no organization to fall back to. An empty
// role means the caller isn't a member.
func newFixture(t *testing.T, role models.ProjectRole) *fixture {
	t.Helper()
	w := testseed.New(t)
	f := &fixture{
		World: w, ops: New(Deps{HmacSecret: []byte("test-hmac-secret"), DB: w.DB, Authz: w.Authz, Audit: w.Audit, Tx: w.Tx}),
		project: w.AProject("testco"), caller: w.Actor("caller@trieoh.com"),
	}
	if role != "" {
		w.ProjectMember(f.project, f.caller, role)
	}
	f.ctx = testseed.As(f.caller)
	return f
}

// create mints a key for subject, or for the caller when it's nil.
func (f *fixture) create(subject *models.Actor) (*models.CreateAPIKeyResponse, error) {
	who := testseed.Caller(f.ctx)
	if subject == nil {
		return f.ops.CreateAPIKey(f.ctx, who, nil, new("deploy key"), new("prod"), nil, f.project.ID)
	}
	return f.ops.CreateAPIKey(f.ctx, who, &subject.ID, new("deploy key"), new("prod"), nil, f.project.ID)
}

// service is one of project's own service actors.
func (f *fixture) service(project *models.Project, email string) *models.Actor {
	return f.Actor(email, testseed.InProject(project.ID), testseed.OfType(models.ServiceActorType))
}

// TestCreateAPIKeySelfBoundMintRequiresAdmin pins the fix: a platform-level
// client minting a self-bound key in a project they hold no role in is
// forbidden. Before the fix the membership check only fired for
// impersonation mints, so the self-bound path silently bypassed the seam.
func TestCreateAPIKeySelfBoundMintRequiresAdmin(t *testing.T) {
	_, err := newFixture(t, "").create(nil)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("expected forbidden for non-member self-bound mint, got %v", err)
	}
}

func TestCreateAPIKeySelfBoundAdminPasses(t *testing.T) {
	f := newFixture(t, models.ProjectRoleAdmin)

	created, err := f.create(nil)
	if err != nil {
		t.Fatalf("expected admin self-bound mint to pass, got %v", err)
	}
	if created.Key == nil || created.RawKey == "" {
		t.Fatalf("expected a minted key, got %+v", created)
	}
	if created.Key.SubjectID != f.caller.ID {
		t.Fatalf("self-bound key subject = %v, want caller %v", created.Key.SubjectID, f.caller.ID)
	}
	if created.Key.CreatedBy != f.caller.ID {
		t.Fatalf("created_by = %v, want caller %v", created.Key.CreatedBy, f.caller.ID)
	}
}

func TestCreateAPIKeyImpersonationMemberForbidden(t *testing.T) {
	f := newFixture(t, models.ProjectRoleMember)

	_, err := f.create(f.service(f.project, "svc@testco.com"))
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("expected forbidden for member impersonation mint, got %v", err)
	}
}

func TestCreateAPIKeyImpersonationAdminPasses(t *testing.T) {
	f := newFixture(t, models.ProjectRoleAdmin)
	subject := f.service(f.project, "svc@testco.com")

	created, err := f.create(subject)
	if err != nil {
		t.Fatalf("expected admin impersonation mint to pass, got %v", err)
	}
	if created.Key.SubjectID != subject.ID {
		t.Fatalf("key subject = %v, want %v", created.Key.SubjectID, subject.ID)
	}
}

// A key acts as its subject, so an admin can't mint one for anyone outside
// the project's own service and machine actors.
func TestCreateAPIKeySubjectRefused(t *testing.T) {
	f := newFixture(t, models.ProjectRoleOwner)
	cases := []struct {
		name    string
		subject *models.Actor
		want    error
	}{
		{"platform actor", f.Actor("human@trieoh.com"), errs.ErrActorOutsideProject},
		{"another project's service", f.service(f.AProject("other"), "svc@other.com"), errs.ErrActorOutsideProject},
		{"human of the project", f.Actor("human@testco.com", testseed.InProject(f.project.ID)), libauthz.ErrInsufficientRole},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.create(tc.subject)
			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
		})
	}
}
