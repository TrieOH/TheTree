package audit_log

import (
	"context"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"
)

type Deps struct {
	Entries ports.AuditRepo
	Authz   *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) list(ctx context.Context, scope models.AuditScope, f models.AuditFilter) (*models.AuditEntryList, error) {
	return models.NewPage(f.Limit, func(e *models.AuditEntry) uuid.UUID { return e.ID }, func(limit int) ([]models.AuditEntry, error) {
		return o.Entries.List(ctx, scope, f, limit)
	})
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
