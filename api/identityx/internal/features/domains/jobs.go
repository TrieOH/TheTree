package domains

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/db"
	"IdentityX/internal/features/audit_log"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// Jobs is what domains does on its own.
func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("domains.recheck", o.Recheck)}
}

// Recheck looks every verified domain's challenge record up again.
func (o *Operations) Recheck(ctx context.Context) error { return o.recheck(ctx, time.Now) }

// DomainGracePeriod is how long a verified domain may keep failing its
// re-check before it goes back to unverified.
const DomainGracePeriod = 7 * 24 * time.Hour

// recheck re-checks every verified domain's challenge record. A missing
// record starts the grace period, a found one clears it, and a lookup that got
// no answer changes nothing: DNS being down is not proof the record is gone.
func (o *Operations) recheck(ctx context.Context, clock func() time.Time) error {
	verified, err := o.DB.ListVerifiedProjectDomains(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for i := range verified {
		errs = append(errs, o.recheckDomain(ctx, clock, &verified[i]))
	}
	return errors.Join(errs...)
}

func (o *Operations) recheckDomain(ctx context.Context, clock func() time.Time, p *models.Project) error {
	if p.Domain == nil || p.DomainToken == nil {
		return nil
	}
	values, err := o.DNS.LookupTXT(ctx, RecordName(*p.Domain))
	if err != nil {
		telemetry.Log().WarnContext(ctx, "domain recheck lookup failed",
			slog.String("project_id", p.ID.String()),
			slog.String("domain", *p.Domain),
			telemetry.Err(err),
		)
		return nil
	}

	now := clock()
	if Proves(values, *p.DomainToken) {
		return o.DB.RecordProjectDomainCheck(ctx, db.RecordProjectDomainCheckParams{ID: p.ID, CheckedAt: &now})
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
		return o.unverify(audit_log.AsSystem(ctx), p, failedAt)
	}
	return o.DB.RecordProjectDomainCheck(ctx, db.RecordProjectDomainCheckParams{ID: p.ID, CheckedAt: &now, CheckFailedAt: &failedAt})
}

// unverify ends the domain's own grace. The project's, if it was verified,
// counts from when the domain started to fail, so that the two don't add up.
func (o *Operations) unverify(ctx context.Context, p *models.Project, failedAt time.Time) error {
	err := o.DB.WithTx(ctx, func(ctx context.Context) error {
		err := o.DB.UnverifyProjectDomain(ctx, p.ID)
		if err != nil {
			return err
		}
		err = o.Audit.Record(ctx, audit_log.Event{
			Action: models.AuditProjectDomainUnverified,
			Target: &p.ID,
			Before: audit_log.Fields{"domain": p.Domain},
		})
		if err != nil {
			return err
		}
		_, err = o.Verification.RefreshIn(ctx, p.ID, &failedAt)
		return err
	})
	if err != nil {
		return err
	}
	// The directory never shows an unverified domain. A job has no response
	// to carry the purge.
	err = o.Queue.Signal(ctx, httpcache.Purged(cachetags.Directory))
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "could not purge the directory after a domain lost its verification",
			slog.String("project_id", p.ID.String()), telemetry.Err(err))
	}
	return nil
}
