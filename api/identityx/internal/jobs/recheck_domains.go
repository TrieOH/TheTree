package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"IdentityX/internal/domains"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/telemetry"
)

// DomainGracePeriod is how long a verified domain may keep failing its
// re-check before it goes back to unverified.
const DomainGracePeriod = 7 * 24 * time.Hour

type RecheckDomainsArgs struct{}

func (RecheckDomainsArgs) Kind() string { return "domains.recheck" }

// RecheckDomainsWorker re-checks every verified domain's challenge record.
// A missing record starts the grace period, a found one clears it, and a
// lookup that got no answer changes nothing: DNS being down is not proof
// the record is gone.
type RecheckDomainsWorker struct {
	projects ports.ProjectDomainRepo
	dns      domains.Resolver
	now      func() time.Time
}

func NewRecheckDomainsWorker(projects ports.ProjectDomainRepo, dns domains.Resolver) *RecheckDomainsWorker {
	return &RecheckDomainsWorker{projects: projects, dns: dns, now: time.Now}
}

func (w *RecheckDomainsWorker) Work(ctx context.Context, _ RecheckDomainsArgs) error {
	verified, err := w.projects.ListVerifiedDomains(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for i := range verified {
		err = w.recheck(ctx, &verified[i])
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (w *RecheckDomainsWorker) recheck(ctx context.Context, p *models.Project) error {
	if p.Domain == nil || p.DomainToken == nil {
		return nil
	}
	values, err := w.dns.LookupTXT(ctx, domains.RecordName(*p.Domain))
	if err != nil {
		telemetry.Log().WarnContext(ctx, "domain recheck lookup failed",
			slog.String("project_id", p.ID.String()),
			slog.String("domain", *p.Domain),
			telemetry.Err(err),
		)
		return nil
	}

	now := w.now()
	if domains.Proves(values, *p.DomainToken) {
		return w.projects.RecordDomainCheck(ctx, p.ID, now, nil)
	}

	failedAt := now
	if p.DomainCheckFailedAt != nil {
		failedAt = *p.DomainCheckFailedAt
	}
	if now.Sub(failedAt) >= DomainGracePeriod {
		telemetry.Log().InfoContext(ctx, "domain lost verification after grace period",
			slog.String("project_id", p.ID.String()),
			slog.String("domain", *p.Domain),
		)
		return w.projects.UnverifyDomain(ctx, p.ID)
	}
	return w.projects.RecordDomainCheck(ctx, p.ID, now, &failedAt)
}
