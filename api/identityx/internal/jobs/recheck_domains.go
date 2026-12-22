package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"IdentityX/internal/audit"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/domains"
	"IdentityX/internal/features/verification"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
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
	tx       database.TxRunner
	audit    *audit.Log
	jobs     libjobs.Enqueuer
	// verification starts the grace of a project that isn't verified without
	// its domain.
	verification *verification.Operations
	now          func() time.Time
}

func NewRecheckDomainsWorker(projects ports.ProjectDomainRepo, dns domains.Resolver, tx database.TxRunner, log *audit.Log, jobs libjobs.Enqueuer, verifications *verification.Operations) *RecheckDomainsWorker {
	return &RecheckDomainsWorker{projects: projects, dns: dns, tx: tx, audit: log, jobs: jobs, verification: verifications, now: time.Now}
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
		return w.unverify(audit.AsSystem(ctx), p, failedAt)
	}
	return w.projects.RecordDomainCheck(ctx, p.ID, now, &failedAt)
}

// unverify ends the domain's own grace. The project's, if it was verified,
// counts from when the domain started to fail, so that the two don't add up.
func (w *RecheckDomainsWorker) unverify(ctx context.Context, p *models.Project, failedAt time.Time) error {
	err := w.tx.WithinTx(ctx, func(ctx context.Context) error {
		err := w.projects.UnverifyDomain(ctx, p.ID)
		if err != nil {
			return err
		}
		err = w.audit.Record(ctx, audit.Event{
			Action: models.AuditProjectDomainUnverified,
			Target: &p.ID,
			Before: audit.Fields{"domain": p.Domain},
		})
		if err != nil {
			return err
		}
		_, err = w.verification.RefreshIn(ctx, p.ID, &failedAt)
		return err
	})
	if err != nil {
		return err
	}
	// The directory never shows an unverified domain. A job has no response
	// to carry the purge.
	err = w.jobs.Enqueue(ctx, cachetags.PurgeArgs{Tags: []string{cachetags.Directory}})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "could not purge the directory after a domain lost its verification",
			slog.String("project_id", p.ID.String()), telemetry.Err(err))
	}
	return nil
}
