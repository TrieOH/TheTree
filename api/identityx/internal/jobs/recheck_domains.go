package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"IdentityX/internal/audit"
	"IdentityX/internal/domains"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/telemetry"
)

// DomainGracePeriod is how long a verified domain may keep failing its
// re-check before it goes back to unverified.
const DomainGracePeriod = 7 * 24 * time.Hour

// recheckDomains re-checks every verified domain's challenge record. A missing
// record starts the grace period, a found one clears it, and a lookup that got
// no answer changes nothing: DNS being down is not proof the record is gone.
func (d Deps) recheckDomains(ctx context.Context, clock func() time.Time) error {
	verified, err := d.DB.ListVerifiedProjectDomains(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for i := range verified {
		errs = append(errs, d.recheckDomain(ctx, clock, &verified[i]))
	}
	return errors.Join(errs...)
}

func (d Deps) recheckDomain(ctx context.Context, clock func() time.Time, p *models.Project) error {
	if p.Domain == nil || p.DomainToken == nil {
		return nil
	}
	values, err := d.DNS.LookupTXT(ctx, domains.RecordName(*p.Domain))
	if err != nil {
		telemetry.Log().WarnContext(ctx, "domain recheck lookup failed",
			slog.String("project_id", p.ID.String()),
			slog.String("domain", *p.Domain),
			telemetry.Err(err),
		)
		return nil
	}

	now := clock()
	if domains.Proves(values, *p.DomainToken) {
		return d.DB.RecordProjectDomainCheck(ctx, sqlc.RecordProjectDomainCheckParams{ID: p.ID, CheckedAt: &now})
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
		return d.unverify(audit.AsSystem(ctx), p)
	}
	return d.DB.RecordProjectDomainCheck(ctx, sqlc.RecordProjectDomainCheckParams{ID: p.ID, CheckedAt: &now, CheckFailedAt: &failedAt})
}

func (d Deps) unverify(ctx context.Context, p *models.Project) error {
	return d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := d.DB.UnverifyProjectDomain(ctx, p.ID)
		if err != nil {
			return err
		}
		return d.Audit.Record(ctx, audit.Event{
			Action: models.AuditProjectDomainUnverified,
			Target: &p.ID,
			Before: audit.Fields{"domain": p.Domain},
		})
	})
}
