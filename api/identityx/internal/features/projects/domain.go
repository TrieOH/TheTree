package projects

import (
	"context"
	"errors"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/domains"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
)

// SetProjectDomain registers domain as the project's domain, unverified, with a
// new challenge token. The same domain again is a no-op, so a retried request
// doesn't invalidate a record the project already published.
func (o *Operations) SetProjectDomain(ctx context.Context, projectID uuid.UUID, domain string) (*models.Project, error) {
	host, err := domains.Normalize(domain)
	if err != nil {
		return nil, err
	}
	err = o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if project.Domain != nil && *project.Domain == host {
		return project, nil
	}
	return o.replaceDomain(ctx, models.AuditProjectDomainSet, project, &host, new(domains.NewToken()))
}

// replaceDomain sets or clears the project's domain and records it,
// together.
func (o *Operations) replaceDomain(ctx context.Context, action models.AuditAction, project *models.Project, domain, token *string) (*models.Project, error) {
	var updated *models.Project
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		updated, err = o.DB.SetProjectDomain(ctx, sqlc.SetProjectDomainParams{ID: project.ID, Domain: domain, DomainToken: token})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action: action,
			Target: &project.ID,
			Before: audit.Fields{"domain": project.Domain, "verified": project.DomainVerifiedAt != nil},
			After:  audit.Fields{"domain": domain, "verified": false},
		})
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Directory)
	o.Verification.Refresh(ctx, project.ID)
	return updated, nil
}

func (o *Operations) RemoveProjectDomain(ctx context.Context, projectID uuid.UUID) error {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil || project.Domain == nil {
		return err
	}
	_, err = o.replaceDomain(ctx, models.AuditProjectDomainRemoved, project, nil, nil)
	return err
}

// VerifyProjectDomain checks the project's challenge record and marks the domain
// verified. A domain held by another project moves here only when that
// project's own record is gone; both records live at the same name, so
// one lookup answers both.
func (o *Operations) VerifyProjectDomain(ctx context.Context, projectID uuid.UUID) (*models.Project, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if project.Domain == nil || project.DomainToken == nil {
		return nil, errs.ErrDomainNotSet
	}
	if project.DomainVerifiedAt != nil {
		return project, nil
	}
	domain := *project.Domain

	values, err := o.DNS.LookupTXT(ctx, domains.RecordName(domain))
	if err != nil {
		return nil, errors.Join(errs.ErrDomainLookupFailed, err)
	}
	event := audit.Event{
		Action: models.AuditProjectDomainVerified,
		Target: &project.ID,
		After:  audit.Fields{"domain": domain},
	}
	if !domains.Proves(values, *project.DomainToken) {
		event.Failed = true
		o.Audit.Observe(ctx, event)
		return nil, errs.ErrDomainNotVerified
	}

	var verified, loser *models.Project
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		holder, err := o.DB.GetVerifiedDomainHolder(ctx, &domain)
		switch {
		case errors.Is(err, errs.ErrProjectNotFound):
		case err != nil:
			return err
		case holder.ID != project.ID:
			if holder.DomainToken != nil && domains.Proves(values, *holder.DomainToken) {
				return errs.ErrDomainTaken
			}
			err = o.DB.UnverifyProjectDomain(ctx, holder.ID)
			if err != nil {
				return err
			}
			loser = holder
			// The other project learns that it lost the domain, not who
			// proved it.
			err = o.Audit.Record(audit.AsSystem(ctx), audit.Event{
				Action: models.AuditProjectDomainUnverified,
				Target: &holder.ID,
				Before: audit.Fields{"domain": domain},
			})
			if err != nil {
				return err
			}
		}
		verified, err = o.DB.MarkProjectDomainVerified(ctx, sqlc.MarkProjectDomainVerifiedParams{ID: project.ID, Domain: &domain, Now: new(time.Now())})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	if err != nil {
		return nil, err
	}
	// The project that may have lost the domain is on these pages too.
	httpcache.Purge(ctx, cachetags.Directory)
	if loser != nil {
		o.Verification.RefreshSince(ctx, loser.ID, loser.DomainCheckFailedAt)
	}
	o.Verification.Refresh(ctx, project.ID)
	return verified, nil
}
