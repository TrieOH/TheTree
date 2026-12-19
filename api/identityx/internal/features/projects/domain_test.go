package projects

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/domains"
	"IdentityX/models"
	"IdentityX/ports"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

type fakeDNS struct {
	values []string
	err    error
}

func (f fakeDNS) LookupTXT(context.Context, string) ([]string, error) { return f.values, f.err }

// newDomainOps wires a project with an unverified domain that the caller
// holds role on.
func newDomainOps(t *testing.T, role models.ProjectRole, dns fakeDNS) (*Operations, ports.ProjectDomainRepo, context.Context, *models.Project) {
	t.Helper()
	ctrl := mock.NewMockController(t)
	caller := uuid.New()
	project := &models.Project{ID: uuid.New(), Domain: new("payssage.trieoh.com"), DomainToken: new("mine")}
	projects := mock.Mock[ports.ProjectRepo](ctrl)
	mock.When(projects.GetRole(mock.AnyContext(), mock.Equal(caller), mock.Equal(project.ID))).ThenReturn(role, nil)
	mock.When(projects.GetByID(mock.AnyContext(), mock.Equal(project.ID))).ThenReturn(project, nil)
	domainRepo := mock.Mock[ports.ProjectDomainRepo](ctrl)
	mock.When(domainRepo.GetByID(mock.AnyContext(), mock.Equal(project.ID))).ThenReturn(project, nil)
	ops := New(Deps{
		Projects: projects,
		Domains:  domainRepo,
		Authz:    authz.New(mock.Mock[ports.OrganizationRepo](ctrl), projects, mock.Mock[ports.PlatformRolesRepo](ctrl)),
		Tx:       database.NoTx{},
		DNS:      dns,
	})
	ctx := models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: caller, Type: models.HumanActorType},
	})
	return ops, domainRepo, ctx, project
}

func TestVerifyDomainNeedsAdmin(t *testing.T) {
	ops, _, ctx, project := newDomainOps(t, models.ProjectRoleMember, fakeDNS{})
	_, err := ops.VerifyProjectDomain(ctx, project.ID)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("err = %v; want insufficient role", err)
	}
}

func TestVerifyDomainWithoutRecord(t *testing.T) {
	ops, _, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, fakeDNS{values: []string{"idx-verify=other"}})
	_, err := ops.VerifyProjectDomain(ctx, project.ID)
	if !errors.Is(err, errs.ErrDomainNotVerified) {
		t.Fatalf("err = %v; want domain not verified", err)
	}
}

func TestVerifyDomainLookupFailure(t *testing.T) {
	ops, _, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, fakeDNS{err: domains.ErrLookupFailed})
	_, err := ops.VerifyProjectDomain(ctx, project.ID)
	if !errors.Is(err, errs.ErrDomainLookupFailed) {
		t.Fatalf("err = %v; want lookup failed", err)
	}
}

func TestVerifyDomainUnheld(t *testing.T) {
	ops, projects, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, fakeDNS{values: []string{"idx-verify=mine"}})
	mock.When(projects.GetVerifiedDomainHolder(mock.AnyContext(), mock.Equal("payssage.trieoh.com"))).
		ThenReturn(nil, errs.ErrProjectNotFound)
	now := time.Now()
	mock.When(projects.MarkDomainVerified(mock.AnyContext(), mock.Equal(project.ID), mock.Equal("payssage.trieoh.com"), mock.Any[time.Time]())).
		ThenReturn(&models.Project{ID: project.ID, DomainVerifiedAt: &now}, nil)

	got, err := ops.VerifyProjectDomain(ctx, project.ID)
	if err != nil || got.DomainVerifiedAt == nil {
		t.Fatalf("got %v, %v; want verified", got, err)
	}
}

func TestVerifyDomainHeldWhileHolderRecordStays(t *testing.T) {
	ops, projects, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, fakeDNS{values: []string{"idx-verify=mine", "idx-verify=theirs"}})
	holder := &models.Project{ID: uuid.New(), DomainToken: new("theirs")}
	mock.When(projects.GetVerifiedDomainHolder(mock.AnyContext(), mock.Any[string]())).ThenReturn(holder, nil)

	_, err := ops.VerifyProjectDomain(ctx, project.ID)
	if !errors.Is(err, errs.ErrDomainTaken) {
		t.Fatalf("err = %v; want domain taken", err)
	}
	_ = mock.Verify(projects, mock.Never()).UnverifyDomain(mock.AnyContext(), mock.Any[uuid.UUID]())
}

func TestVerifyDomainTakesOverWhenHolderRecordGone(t *testing.T) {
	ops, projects, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, fakeDNS{values: []string{"idx-verify=mine"}})
	holder := &models.Project{ID: uuid.New(), DomainToken: new("theirs")}
	mock.When(projects.GetVerifiedDomainHolder(mock.AnyContext(), mock.Any[string]())).ThenReturn(holder, nil)
	mock.When(projects.UnverifyDomain(mock.AnyContext(), mock.Equal(holder.ID))).ThenReturn(nil)
	now := time.Now()
	mock.When(projects.MarkDomainVerified(mock.AnyContext(), mock.Equal(project.ID), mock.Any[string](), mock.Any[time.Time]())).
		ThenReturn(&models.Project{ID: project.ID, DomainVerifiedAt: &now}, nil)

	_, err := ops.VerifyProjectDomain(ctx, project.ID)
	if err != nil {
		t.Fatalf("VerifyDomain: %v", err)
	}
	_ = mock.Verify(projects, mock.Once()).UnverifyDomain(mock.AnyContext(), mock.Equal(holder.ID))
}

func TestSetSameDomainKeepsToken(t *testing.T) {
	ops, projects, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, fakeDNS{})
	got, err := ops.SetProjectDomain(ctx, project.ID, "https://PAYSSAGE.trieoh.com/")
	if err != nil || got != project {
		t.Fatalf("got %v, %v; want the unchanged project", got, err)
	}
	_, _ = mock.Verify(projects, mock.Never()).SetDomain(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[*string](), mock.Any[*string]())
}
