package projects

import (
	"context"
	"errors"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/domains"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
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
	return o.DB.SetProjectDomain(ctx, sqlc.SetProjectDomainParams{ID: projectID, Domain: &host, DomainToken: new(domains.NewToken())})
}

func (o *Operations) RemoveProjectDomain(ctx context.Context, projectID uuid.UUID) error {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	_, err = o.DB.SetProjectDomain(ctx, sqlc.SetProjectDomainParams{ID: projectID})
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
	if !domains.Proves(values, *project.DomainToken) {
		return nil, errs.ErrDomainNotVerified
	}

	var verified *models.Project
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
		}
		verified, err = o.DB.MarkProjectDomainVerified(ctx, sqlc.MarkProjectDomainVerifiedParams{ID: project.ID, Domain: &domain, Now: new(time.Now())})
		return err
	})
	if err != nil {
		return nil, err
	}
	return verified, nil
}
