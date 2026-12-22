package jobs

import (
	"context"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/cachetags"
	"IdentityX/internal/domains"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// txt is what the DNS answers for the domain's challenge record.
type txt struct {
	values []string
	err    error
}

func resolver(ctrl *matchers.MockController, domain string, answer txt) domains.Resolver {
	dns := mock.Mock[domains.Resolver](ctrl)
	_ = mock.When(dns.LookupTXT(mock.AnyContext(), mock.Equal(domains.RecordName(domain)))).ThenReturn(answer.values, answer.err)
	return dns
}

func verifiedProject(failedAt *time.Time) models.Project {
	d, tok, now := "payssage.trieoh.com", "tok", time.Now()
	return models.Project{ID: uuid.New(), Domain: &d, DomainToken: &tok, DomainVerifiedAt: &now, DomainCheckFailedAt: failedAt}
}

// recheck fails when the directory isn't purged exactly when the project
// loses its domain.
func recheck(t *testing.T, p models.Project, dns txt, now time.Time, losesIt bool) ports.ProjectDomainRepo {
	t.Helper()
	ctrl := mock.NewMockController(t)
	repo := mock.Mock[ports.ProjectDomainRepo](ctrl)
	purges := mock.Mock[libjobs.Enqueuer](ctrl)
	mock.When(repo.ListVerifiedDomains(mock.AnyContext())).ThenReturn([]models.Project{p}, nil)
	w := NewRecheckDomainsWorker(repo, resolver(ctrl, *p.Domain, dns), database.NoTx{}, nil, purges, nil)
	w.now = func() time.Time { return now }
	err := w.Work(context.Background(), RecheckDomainsArgs{})
	if err != nil {
		t.Fatalf("Work: %v", err)
	}
	purged := mock.Verify(purges, mock.Never())
	if losesIt {
		purged = mock.Verify(purges, mock.Once())
	}
	_ = purged.Enqueue(mock.AnyContext(), mock.Equal[libjobs.Job](cachetags.PurgeArgs{Tags: []string{cachetags.Directory}}))
	return repo
}

func TestRecheckPassingClearsGrace(t *testing.T) {
	now := time.Now()
	started := now.Add(-48 * time.Hour)
	p := verifiedProject(&started)
	repo := recheck(t, p, txt{values: []string{"idx-verify=tok"}}, now, false)
	_ = mock.Verify(repo, mock.Once()).RecordDomainCheck(mock.AnyContext(), mock.Equal(p.ID), mock.Equal(now), mock.Equal[*time.Time](nil))
}

func TestRecheckMissingStartsGrace(t *testing.T) {
	now := time.Now()
	p := verifiedProject(nil)
	repo := recheck(t, p, txt{}, now, false)
	_ = mock.Verify(repo, mock.Once()).RecordDomainCheck(mock.AnyContext(), mock.Equal(p.ID), mock.Equal(now), mock.Equal(&now))
	_ = mock.Verify(repo, mock.Never()).UnverifyDomain(mock.AnyContext(), mock.Any[uuid.UUID]())
}

func TestRecheckMissingPastGraceUnverifies(t *testing.T) {
	now := time.Now()
	started := now.Add(-DomainGracePeriod)
	p := verifiedProject(&started)
	repo := recheck(t, p, txt{}, now, true)
	_ = mock.Verify(repo, mock.Once()).UnverifyDomain(mock.AnyContext(), mock.Equal(p.ID))
}

func TestRecheckLookupFailureChangesNothing(t *testing.T) {
	p := verifiedProject(nil)
	repo := recheck(t, p, txt{err: domains.ErrLookupFailed}, time.Now(), false)
	_ = mock.Verify(repo, mock.Never()).RecordDomainCheck(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[time.Time](), mock.Any[*time.Time]())
	_ = mock.Verify(repo, mock.Never()).UnverifyDomain(mock.AnyContext(), mock.Any[uuid.UUID]())
}
