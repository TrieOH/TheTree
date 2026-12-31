package domains_test

import (
	"net/http"
	"testing"
	"time"

	"IdentityX/internal/features/domains"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

const domain = "payssage.trieoh.com"

// fixture is a project that says the domain is its own.
type fixture struct {
	*api.API

	owner   *api.Person
	project *models.Project
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{API: api.New(t)}
	f.owner = f.Person("owner@example.com")
	f.project = f.claim("payssage")
	return f
}

// claim is a new project that says the domain is its own.
func (f *fixture) claim(slug string) *models.Project {
	f.T.Helper()
	project := f.Project(f.owner, nil, slug)
	f.owner.Call(http.MethodPut, api.ProjectPath(project, "/domain"), api.Object{"domain": domain}).Is(http.StatusOK)
	return f.now(project)
}

// publish puts what proves the domain in the DNS, for these projects alone.
func (f *fixture) publish(projects ...*models.Project) {
	values := append(make([]string, 0, 1+len(projects)), "v=spf1 -all")
	for _, p := range projects {
		values = append(values, domains.RecordValue(*p.DomainToken))
	}
	f.DNS.TXT(domains.RecordName(domain), values...)
}

func (f *fixture) verify(project *models.Project) apitest.Answer {
	f.T.Helper()
	return f.owner.Call(http.MethodPost, api.ProjectPath(project, "/domain:verify"), nil)
}

// now is a project as it is now.
func (f *fixture) now(project *models.Project) *models.Project {
	f.T.Helper()
	p, err := f.DB.GetProjectByID(f.T.Context(), project.ID)
	api.Must(f.T, "read the project", err)
	return p
}

func TestVerifyingADomain(t *testing.T) {
	f := newFixture(t)
	member := f.Person("member@example.com")
	f.Join(api.ProjectPath(f.project, ""), f.owner, member, models.InvitationRoleMember)
	member.Call(http.MethodPost, api.ProjectPath(f.project, "/domain:verify"), nil).Problem(http.StatusForbidden, "insufficient-role")

	f.publish()
	f.verify(f.project).Problem(http.StatusUnprocessableEntity, "domain-not-verified")
	f.publish(f.project)
	if got := f.verify(f.project).Read[models.Project](http.StatusOK); got.DomainVerifiedAt == nil {
		t.Errorf("answered %+v, want it verified", got)
	}
	if f.now(f.project).DomainVerifiedAt == nil {
		t.Error("the domain isn't stored as verified")
	}
}

func TestVerifyingWithTheDNSDown(t *testing.T) {
	f := newFixture(t)
	f.DNS.Down()
	f.verify(f.project).Problem(http.StatusServiceUnavailable, "domain-lookup-failed")
}

// A verified domain is its holder's until their record is gone.
func TestTakingOverADomain(t *testing.T) {
	f := newFixture(t)
	other := f.claim("other")
	f.publish(f.project, other)
	f.verify(f.project).Is(http.StatusOK)

	f.verify(other).Problem(http.StatusConflict, "domain-taken")
	if f.now(f.project).DomainVerifiedAt == nil || f.now(other).DomainVerifiedAt != nil {
		t.Fatal("the domain changed hands while its holder still proves it")
	}
	f.publish(other)
	f.verify(other).Is(http.StatusOK)
	if f.now(f.project).DomainVerifiedAt != nil || f.now(other).DomainVerifiedAt == nil {
		t.Fatal("the domain didn't change hands")
	}
}

func TestSettingTheSameDomainKeepsItsToken(t *testing.T) {
	f := newFixture(t)
	f.owner.Call(http.MethodPut, api.ProjectPath(f.project, "/domain"), api.Object{"domain": "https://PAYSSAGE.trieoh.com/"}).Is(http.StatusOK)
	if *f.now(f.project).DomainToken != *f.project.DomainToken {
		t.Error("whoever has already published the record has to publish another")
	}
}

// Every day the verified ones are looked up again. One that fails has a week to
// come back.
func TestRecheckingADomain(t *testing.T) {
	const week = domains.DomainGracePeriod
	for name, tc := range map[string]struct {
		failingFor time.Duration // 0 when it isn't
		dns        func(*fixture)
		check      func(before, after *models.Project) bool
	}{
		"found again": {48 * time.Hour, func(f *fixture) { f.publish(f.project) }, func(_, after *models.Project) bool {
			return after.DomainVerifiedAt != nil && after.DomainCheckedAt != nil && after.DomainCheckFailedAt == nil
		}},
		"missing": {0, func(f *fixture) { f.publish() }, func(_, after *models.Project) bool {
			return after.DomainVerifiedAt != nil && after.DomainCheckedAt != nil && after.DomainCheckFailedAt != nil && after.DomainCheckFailedAt.Equal(*after.DomainCheckedAt)
		}},
		"missing for almost a week": {week - time.Hour, func(f *fixture) { f.publish() }, func(before, after *models.Project) bool {
			return after.DomainVerifiedAt != nil && after.DomainCheckFailedAt != nil && after.DomainCheckFailedAt.Equal(*before.DomainCheckFailedAt)
		}},
		"missing for a week": {week, func(f *fixture) { f.publish() }, func(_, after *models.Project) bool {
			return after.DomainVerifiedAt == nil
		}},
		"no answer": {0, func(f *fixture) { f.DNS.Down() }, func(_, after *models.Project) bool {
			return after.DomainVerifiedAt != nil && after.DomainCheckedAt == nil && after.DomainCheckFailedAt == nil
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.publish(f.project)
			f.verify(f.project).Is(http.StatusOK)
			f.Exec(`UPDATE projects SET domain_checked_at = NULL WHERE id = $1`, f.project.ID)
			if tc.failingFor != 0 {
				f.Exec(`UPDATE projects SET domain_check_failed_at = $2 WHERE id = $1`, f.project.ID, time.Now().Add(-tc.failingFor))
			}
			before := f.now(f.project)
			f.Jobs.Take()

			tc.dns(f)
			f.RunJob(t, "domains.recheck")
			after := f.now(f.project)
			if !tc.check(before, after) {
				t.Errorf("before %+v\nafter %+v", before, after)
			}
			purges := len(jobstest.Args[httpcache.PurgeMessage](t, f.Jobs.Take(), httpcache.PurgeKind))
			if lost := after.DomainVerifiedAt == nil; (purges == 1) != lost {
				t.Errorf("the directory was purged %d times, and it lost its domain: %v", purges, lost)
			}
		})
	}
}
