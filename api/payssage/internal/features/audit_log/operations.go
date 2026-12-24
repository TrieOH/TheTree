package audit_log

import (
	"context"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

type Deps struct {
	Entries ports.AuditRepo
	Authz   *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) list(ctx context.Context, scope models.AuditScope, f models.AuditFilter) (*models.AuditEntryList, error) {
	limit := defaultLimit
	if f.Limit != nil {
		limit = min(max(*f.Limit, 1), maxLimit)
	}
	// One more than asked for, to know if there are others.
	items, err := o.Entries.List(ctx, scope, f, limit+1)
	if err != nil {
		return nil, err
	}
	list := &models.AuditEntryList{Items: items}
	if len(items) > limit {
		list.Items, list.NextCursor = items[:limit], &items[limit-1].ID
	}
	return list, nil
}

func (o *Operations) ListWalletAuditLog(ctx context.Context, walletID uuid.UUID, f models.AuditFilter) (*models.AuditEntryList, error) {
	_, _, err := o.Authz.AnyWallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.list(ctx, models.AuditScope{WalletID: &walletID}, f)
}

// ListOrganizationAuditLog has the organization and all its wallets.
func (o *Operations) ListOrganizationAuditLog(ctx context.Context, organizationID uuid.UUID, f models.AuditFilter) (*models.AuditEntryList, error) {
	_, _, err := o.Authz.AnyOrg(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.list(ctx, models.AuditScope{OrganizationID: &organizationID}, f)
}

// ListMyAuditLog is what the caller did. What someone else did to them would
// show that person's address.
func (o *Operations) ListMyAuditLog(ctx context.Context, f models.AuditFilter) (*models.AuditEntryList, error) {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return nil, err
	}
	return o.list(ctx, models.AuditScope{ActorID: &ident.Sub.ID}, f)
}
