package projects

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"IdentityX/errs"
	"IdentityX/internal/domains"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

const testDomain = "payssage.trieoh.com"

// txt is what the DNS answers for the domain's challenge record.
type txt struct {
	values []string
	err    error
}

// newDomainOps seeds a project with an unverified domain that the caller
// holds role on.
func newDomainOps(t *testing.T, role models.ProjectRole, answer txt) (*Operations, *testseed.World, context.Context, *models.Project) {
	t.Helper()
	w := testseed.New(t)
	project := withDomain(t, w, "payssage", "mine")
	caller := w.Actor("caller@trieoh.com")
	w.ProjectMember(project, caller, role)

	dns := mock.Mock[domains.Resolver](mock.NewMockController(t))
	_ = mock.When(dns.LookupTXT(mock.AnyContext(), mock.Equal(domains.RecordName(testDomain)))).ThenReturn(answer.values, answer.err)
	return New(Deps{DB: w.DB, Authz: w.Authz, Audit: w.Audit, Tx: w.Tx, DNS: dns}), w, testseed.As(caller), project
}

// withDomain is a project that says testDomain is its own.
func withDomain(t *testing.T, w *testseed.World, slug, token string) *models.Project {
	t.Helper()
	owner := w.Actor(slug + "-owner@trieoh.com")
	project, err := w.DB.CreateProject(context.Background(), sqlc.CreateProjectParams{
		OwnerID: &owner.ID, BrandSlug: slug, Name: slug, Metadata: json.RawMessage(`{}`),
		Domain: new(testDomain), DomainToken: &token,
	})
	if err != nil {
		t.Fatalf("create project %s: %v", slug, err)
	}
	return project
}

// holder is another project, whose claim to testDomain was verified.
func holder(t *testing.T, w *testseed.World) *models.Project {
	t.Helper()
	project := withDomain(t, w, "holder", "theirs")
	w.Exec(`UPDATE projects SET domain_verified_at = NOW() WHERE id = $1`, project.ID)
	return project
}

func verified(w *testseed.World, project *models.Project) bool {
	return testseed.Read[bool](w, `SELECT domain_verified_at IS NOT NULL FROM projects WHERE id = $1`, project.ID)
}

func TestVerifyDomainNeedsAdmin(t *testing.T) {
	ops, _, ctx, project := newDomainOps(t, models.ProjectRoleMember, txt{})
	_, err := ops.VerifyProjectDomain(ctx, project.ID)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("err = %v; want insufficient role", err)
	}
}

func TestVerifyDomainWithoutRecord(t *testing.T) {
	ops, _, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, txt{values: []string{"idx-verify=other"}})
	_, err := ops.VerifyProjectDomain(ctx, project.ID)
	if !errors.Is(err, errs.ErrDomainNotVerified) {
		t.Fatalf("err = %v; want domain not verified", err)
	}
}

func TestVerifyDomainLookupFailure(t *testing.T) {
	ops, _, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, txt{err: domains.ErrLookupFailed})
	_, err := ops.VerifyProjectDomain(ctx, project.ID)
	if !errors.Is(err, errs.ErrDomainLookupFailed) {
		t.Fatalf("err = %v; want lookup failed", err)
	}
}

func TestVerifyDomainUnheld(t *testing.T) {
	ops, w, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, txt{values: []string{"idx-verify=mine"}})

	got, err := ops.VerifyProjectDomain(ctx, project.ID)
	if err != nil || got.DomainVerifiedAt == nil {
		t.Fatalf("got %v, %v; want verified", got, err)
	}
	if !verified(w, project) {
		t.Fatal("the domain isn't stored as verified")
	}
}

func TestVerifyDomainHeldWhileHolderRecordStays(t *testing.T) {
	ops, w, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, txt{values: []string{"idx-verify=mine", "idx-verify=theirs"}})
	held := holder(t, w)

	_, err := ops.VerifyProjectDomain(ctx, project.ID)
	if !errors.Is(err, errs.ErrDomainTaken) {
		t.Fatalf("err = %v; want domain taken", err)
	}
	if !verified(w, held) || verified(w, project) {
		t.Fatal("the domain changed hands while its holder still proves it")
	}
}

func TestVerifyDomainTakesOverWhenHolderRecordGone(t *testing.T) {
	ops, w, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, txt{values: []string{"idx-verify=mine"}})
	held := holder(t, w)

	_, err := ops.VerifyProjectDomain(ctx, project.ID)
	if err != nil {
		t.Fatalf("VerifyDomain: %v", err)
	}
	if verified(w, held) || !verified(w, project) {
		t.Fatal("the domain didn't change hands")
	}
}

func TestSetSameDomainKeepsToken(t *testing.T) {
	ops, _, ctx, project := newDomainOps(t, models.ProjectRoleAdmin, txt{})
	got, err := ops.SetProjectDomain(ctx, project.ID, "https://PAYSSAGE.trieoh.com/")
	if err != nil {
		t.Fatalf("SetProjectDomain: %v", err)
	}
	if got.ID != project.ID || got.DomainToken == nil || *got.DomainToken != "mine" {
		t.Fatalf("got %+v; want the unchanged project", got)
	}
}
