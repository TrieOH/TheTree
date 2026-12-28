package domains

import (
	"context"
	"errors"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/gen/jobs"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/rules/authz"
	"IdentityX/models"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
	DNS   Resolver
	// Verification hears when a project gets or loses its domain.
	Verification *verification.Operations
	Queue        *jobs.Queue
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// SetProjectDomain registers domain as the project's domain, unverified, with a
// new challenge token. The same domain again is a no-op, so a retried request
// doesn't invalidate a record the project already published.
func (o *Operations) SetProjectDomain(ctx context.Context, projectID uuid.UUID, domain string) (*models.Project, error) {
	host, err := Normalize(domain)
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
	return o.replaceDomain(ctx, models.AuditProjectDomainSet, project, &host, new(NewToken()))
}

// replaceDomain sets or clears the project's domain and records it,
// together.
func (o *Operations) replaceDomain(ctx context.Context, action models.AuditAction, project *models.Project, domain, token *string) (*models.Project, error) {
	event := audit_log.Event{
		Action: action,
		Target: &project.ID,
		Before: audit_log.Fields{"domain": project.Domain, "verified": project.DomainVerifiedAt != nil},
		After:  audit_log.Fields{"domain": domain, "verified": false},
	}
	var updated *models.Project
	err := o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		var err error
		updated, err = o.DB.SetProjectDomain(ctx, db.SetProjectDomainParams{ID: project.ID, Domain: domain, DomainToken: token})
		return err
	})
	if err != nil {
		return nil, err
	}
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

	values, err := o.DNS.LookupTXT(ctx, RecordName(domain))
	if err != nil {
		return nil, errors.Join(errs.ErrDomainLookupFailed, err)
	}
	event := audit_log.Event{
		Action: models.AuditProjectDomainVerified,
		Target: &project.ID,
		After:  audit_log.Fields{"domain": domain},
	}
	if !Proves(values, *project.DomainToken) {
		o.Audit.FailedIf(ctx, errs.ErrDomainNotVerified, event)
		return nil, errs.ErrDomainNotVerified
	}

	var verified, loser *models.Project
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		holder, err := o.DB.GetVerifiedDomainHolder(ctx, &domain)
		if err != nil {
			return err
		}
		if holder != nil && holder.ID != project.ID {
			if holder.DomainToken != nil && Proves(values, *holder.DomainToken) {
				return errs.ErrDomainTaken
			}
			err = o.DB.UnverifyProjectDomain(ctx, holder.ID)
			if err != nil {
				return err
			}
			loser = holder
			// The other project learns that it lost the domain, not who
			// proved it.
			err = o.Audit.Record(audit_log.AsSystem(ctx), audit_log.Event{
				Action: models.AuditProjectDomainUnverified,
				Target: &holder.ID,
				Before: audit_log.Fields{"domain": domain},
			})
			if err != nil {
				return err
			}
		}
		verified, err = o.DB.MarkProjectDomainVerified(ctx, db.MarkProjectDomainVerifiedParams{ID: project.ID, Domain: &domain, Now: new(time.Now())})
		return err
	})
	if err != nil {
		return nil, err
	}
	if loser != nil {
		o.Verification.RefreshSince(ctx, loser.ID, loser.DomainCheckFailedAt)
	}
	o.Verification.Refresh(ctx, project.ID)
	return verified, nil
}
