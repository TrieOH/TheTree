package api_keys

import (
	"context"
	"errors"
	"testing"

	"IdentityX/internal/testsetup"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

// fixture is a project, and the operations as a caller who may hold a role
// on it.
type fixture struct {
	*testsetup.World

	ops     *Operations
	project *models.Project
	caller  *models.Actor
	ctx     context.Context
}

// newFixture seeds a project with no organization to fall back to. An empty
// role means the caller isn't a member.
func newFixture(t *testing.T, role models.ProjectRole) *fixture {
	t.Helper()
	w := testsetup.New(t)
	f := &fixture{
		World: w, ops: New(Deps{HmacSecret: []byte("test-hmac-secret"), DB: w.DB, Authz: w.Authz, Audit: w.Audit}),
		project: w.AProject("testco"), caller: w.Actor("caller@trieoh.com"),
	}
	if role != "" {
		w.ProjectMember(f.project, f.caller, role)
	}
	f.ctx = testsetup.As(f.caller)
	return f
}

// create mints a key for subject.
func (f *fixture) create(subject *models.Actor) (*models.CreateAPIKeyResponse, error) {
	return f.ops.CreateAPIKey(f.ctx, testsetup.Caller(f.ctx), subject.ID, new("deploy key"), new("prod"), nil, f.project.ID)
}

// service is one of project's own service actors.
func (f *fixture) service(project *models.Project, email string) *models.Actor {
	return f.Actor(email, testsetup.InProject(project.ID), testsetup.OfType(models.ServiceActorType))
}

func TestCreateAPIKeyStrangerForbidden(t *testing.T) {
	f := newFixture(t, "")
	_, err := f.create(f.service(f.project, "svc@testco.com"))
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("expected forbidden for a stranger's mint, got %v", err)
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
	if created.RawKey == "" || created.Key.CreatedBy == nil || *created.Key.CreatedBy != f.caller.ID || created.Key.CreatedWith != nil {
		t.Fatalf("expected a key made by the caller in person, got %+v", created.Key)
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
		{"the caller", f.caller, database.ErrNotFound},
		{"platform actor", f.Actor("human@trieoh.com"), database.ErrNotFound},
		{"another project's service", f.service(f.AProject("other"), "svc@other.com"), database.ErrNotFound},
		{"human of the project", f.Actor("human@testco.com", testsetup.InProject(f.project.ID)), libauthz.ErrInsufficientRole},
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
