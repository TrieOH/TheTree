package domains

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/db"
	"IdentityX/gen/jobs"
	"IdentityX/internal/testsetup"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// recheck re-checks, at now, a project whose domain is verified and has been
// failing since failedAt, and gives the project as it is afterwards. It fails
// when the directory isn't purged exactly when the project loses its domain.
func recheck(t *testing.T, failedAt *time.Time, answer txt, now time.Time) *models.Project {
	t.Helper()
	w, ctx := testsetup.New(t), context.Background()
	const domain = "payssage.trieoh.com"
	owner := w.Actor("owner@trieoh.com")
	p, err := w.DB.CreateProject(ctx, db.CreateProjectParams{
		OwnerID: &owner.ID, BrandSlug: "payssage", Name: "Payssage", Metadata: json.RawMessage(`{}`),
		Domain: new(domain), DomainToken: new("tok"),
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	w.Exec(`UPDATE projects SET domain_verified_at = NOW(), domain_check_failed_at = $2 WHERE id = $1`, p.ID, failedAt)

	dns := mock.Mock[Resolver](mock.NewMockController(t))
	_ = mock.When(dns.LookupTXT(mock.AnyContext(), mock.Equal(RecordName(domain)))).ThenReturn(answer.values, answer.err)
	purges := mock.Mock[libjobs.DelayedEnqueuer](mock.NewMockController(t))
	err = New(Deps{DB: w.DB, Audit: w.Audit, DNS: dns, Queue: jobs.NewQueue(purges)}).recheck(ctx, func() time.Time { return now })
	if err != nil {
		t.Fatalf("recheck: %v", err)
	}
	after, err := w.DB.GetProjectByID(ctx, p.ID)
	if err != nil {
		t.Fatalf("read project: %v", err)
	}
	purged := mock.Verify(purges, mock.Never())
	if after.DomainVerifiedAt == nil {
		purged = mock.Verify(purges, mock.Once())
	}
	_ = purged.Enqueue(mock.AnyContext(), mock.Equal(httpcache.Purged(cachetags.Directory)))
	return after
}

// clock is the time a test runs at, as exact as Postgres keeps it.
func clock() time.Time { return time.Now().Truncate(time.Microsecond) }

func is(got *time.Time, want time.Time) bool { return got != nil && got.Equal(want) }

func TestRecheckPassingClearsGrace(t *testing.T) {
	now := clock()
	p := recheck(t, new(now.Add(-48*time.Hour)), txt{values: []string{"idx-verify=tok"}}, now)
	if p.DomainVerifiedAt == nil || !is(p.DomainCheckedAt, now) || p.DomainCheckFailedAt != nil {
		t.Fatalf("got %+v; want it checked now, with no grace running", p)
	}
}

func TestRecheckMissingStartsGrace(t *testing.T) {
	now := clock()
	p := recheck(t, nil, txt{}, now)
	if p.DomainVerifiedAt == nil || !is(p.DomainCheckedAt, now) || !is(p.DomainCheckFailedAt, now) {
		t.Fatalf("got %+v; want it still verified, its grace starting now", p)
	}
}

func TestRecheckMissingKeepsTheGraceRunning(t *testing.T) {
	now := clock()
	started := now.Add(time.Minute - DomainGracePeriod)
	p := recheck(t, &started, txt{}, now)
	if p.DomainVerifiedAt == nil || !is(p.DomainCheckFailedAt, started) {
		t.Fatalf("got %+v; want it still verified, its grace running since %v", p, started)
	}
}

func TestRecheckMissingPastGraceUnverifies(t *testing.T) {
	now := clock()
	p := recheck(t, new(now.Add(-DomainGracePeriod)), txt{}, now)
	if p.DomainVerifiedAt != nil {
		t.Fatalf("got %+v; want it unverified", p)
	}
}

func TestRecheckLookupFailureChangesNothing(t *testing.T) {
	p := recheck(t, nil, txt{err: ErrLookupFailed}, clock())
	if p.DomainVerifiedAt == nil || p.DomainCheckedAt != nil || p.DomainCheckFailedAt != nil {
		t.Fatalf("got %+v; want it as it was", p)
	}
}
