package audit_log

import (
	"context"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/models"
	"IdentityX/ports"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

type Deps struct {
	Entries ports.AuditReader
	Authz   *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// page reads one page through list: it asks for one entry more than the page
// holds, which is how it knows there is a next one.
func page(f models.AuditFilter, list func(limit int) ([]models.AuditEntry, error)) (*models.AuditEntryList, error) {
	if f.Action != nil && !audit.Known(*f.Action) {
		return nil, errs.ErrInvalidAuditAction
	}
	size := defaultPageSize
	if f.Limit != nil && *f.Limit > 0 {
		size = min(*f.Limit, maxPageSize)
	}
	items, err := list(size + 1)
	if err != nil {
		return nil, err
	}
	out := &models.AuditEntryList{Items: items}
	if len(items) > size {
		out.Items = items[:size]
		out.NextCursor = &items[size-1].ID
	}
	if out.Items == nil {
		out.Items = []models.AuditEntry{}
	}
	return out, nil
}

// withoutAdmins hides which of IdentityX's admins acted on a project from the
// project itself.
func withoutAdmins(f models.AuditFilter) func(*models.AuditEntryList, error) (*models.AuditEntryList, error) {
	return func(list *models.AuditEntryList, err error) (*models.AuditEntryList, error) {
		if err != nil {
			return nil, err
		}
		list.Items = audit.HideAdmins(list.Items, f.ActorID != nil)
		return list, nil
	}
}

// ListPlatformAuditLog is the platform admins' view: the whole log, only its
// important entries unless the caller asks for the routine ones too. Asking
// for one action is asking for it whatever its kind.
func (o *Operations) ListPlatformAuditLog(ctx context.Context, in models.ListPlatformAuditLogInput) (*models.AuditEntryList, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	if in.Action != nil {
		in.IncludeRoutine = new(true)
	}
	return page(models.AuditFilter{Action: in.Action, Limit: in.Limit}, func(limit int) ([]models.AuditEntry, error) {
		return o.Entries.ListPlatform(ctx, in, limit)
	})
}

// ListOrganizationAuditLog is an organization's view, for its owner and
// admins: the organization and all its projects.
func (o *Operations) ListOrganizationAuditLog(ctx context.Context, organizationID uuid.UUID, f models.AuditFilter) (*models.AuditEntryList, error) {
	err := o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	return withoutAdmins(f)(page(f, func(limit int) ([]models.AuditEntry, error) {
		return o.Entries.ListOrganization(ctx, organizationID, f, limit)
	}))
}

// ListProjectAuditLog is a project's view, for its owner and admins: what
// happened in the project, its users' sign-ups and logins included. What a
// member does anywhere else in IdentityX never carries the project's id, so
// no filter can reach it.
func (o *Operations) ListProjectAuditLog(ctx context.Context, projectID uuid.UUID, f models.AuditFilter) (*models.AuditEntryList, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	return withoutAdmins(f)(page(f, func(limit int) ([]models.AuditEntry, error) {
		return o.Entries.ListProject(ctx, projectID, f, limit)
	}))
}

// ListMyAuditLog is the caller's own view.
func (o *Operations) ListMyAuditLog(ctx context.Context, f models.AuditFilter) (*models.AuditEntryList, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return page(f, func(limit int) ([]models.AuditEntry, error) {
		return o.Entries.ListUser(ctx, ident.Sub.ID, f, limit)
	})
}
