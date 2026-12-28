package audit_log

import (
	"context"
	"uuid"

	"payssage/gen/db"
	"payssage/internal/rules/authz"
	"payssage/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/jobs"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("audit.cleanup", o.ForgetOld)}
}

// ForgetOld deletes the entries past their time.
func (o *Operations) ForgetOld(ctx context.Context) error { return o.DB.DeleteExpiredAuditEntries(ctx) }

func (o *Operations) list(ctx context.Context, scope models.AuditScope, f models.AuditFilter) (*models.AuditEntryList, error) {
	return models.NewPage(f.Limit, func(e *models.AuditEntry) uuid.UUID { return e.ID }, func(limit int) ([]models.AuditEntry, error) {
		return o.DB.ListAuditEntries(ctx, db.ListAuditEntriesParams{
			WalletID: scope.WalletID, OrganizationID: scope.OrganizationID, ActorID: scope.ActorID,
			Action: f.Action, TargetID: f.TargetID, Since: f.Since, Until: f.Until, Cursor: f.Cursor, MaxRows: limit,
		})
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
func (o *Operations) ListMyAuditLog(ctx context.Context, caller *idx.Identity, f models.AuditFilter) (*models.AuditEntryList, error) {
	return o.list(ctx, models.AuditScope{ActorID: &caller.Sub.ID}, f)
}
