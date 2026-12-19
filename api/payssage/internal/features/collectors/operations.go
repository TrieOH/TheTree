// Package collectors is the collectors feature: its repo, handlers and
// operations. Build wires it.
package collectors

import (
	"context"
	"payssage/errs"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	Collectors ports.CollectorRepo
	Orgs       ports.OrganizationRepo
	Authz      *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) GetCollector(ctx context.Context, collectorID uuid.UUID) (*models.Collector, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	collector, err := o.Collectors.GetByID(ctx, collectorID)
	if err != nil {
		return nil, err
	}

	if collector.OrganizationID != nil {
		_, err = o.Authz.Org(ctx, *collector.OrganizationID, models.OrganizationRoleMember)
		if err != nil {
			return nil, err
		}
		return collector, nil
	}

	if collector.OwnerID != ident.Sub.ID {
		return nil, errs.ErrNotResourceOwner
	}

	return collector, nil
}

// ListCollectors lists an organization's collectors when organizationID is set,
// and otherwise the caller's own.
func (o *Operations) ListCollectors(ctx context.Context, organizationID *uuid.UUID) ([]models.Collector, error) {
	if organizationID != nil {
		org, err := o.Orgs.GetByID(ctx, *organizationID)
		if err != nil {
			return nil, err
		}
		_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleMember)
		if err != nil {
			return nil, err
		}
		return o.Collectors.ListByOrg(ctx, org.ID)
	}

	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	return o.Collectors.ListByOwner(ctx, ident.Sub.ID)
}
