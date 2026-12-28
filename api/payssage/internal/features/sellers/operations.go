package sellers

import (
	"context"
	"errors"
	"uuid"

	"lib/crypto"
	"payssage/gen/db"
	"payssage/gen/errs"
	"payssage/internal/features/audit_log"
	"payssage/internal/providers"
	"payssage/internal/rules/authz"
	"payssage/models"
)

type Deps struct {
	DB    *db.DB
	Apps  *providers.Apps
	Vault *crypto.Vault
	Authz *authz.Service
	Audit *audit_log.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListWalletSellers(ctx context.Context, walletID uuid.UUID, groupID *string) ([]models.Seller, error) {
	wallet, err := o.DB.GetWalletByID(ctx, walletID)
	if err != nil {
		return nil, err
	}

	err = o.Authz.Payments(ctx, wallet.ID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	app, _, err := o.Apps.ForWallet(ctx, wallet)
	if err != nil && !errors.Is(err, errs.ErrCollectorNeeded) {
		return nil, err
	}
	return o.DB.ListSellersByWallet(ctx, db.ListSellersByWalletParams{WalletID: wallet.ID, Sandbox: app.Sandbox, CollectorID: app.CollectorID, GroupID: groupID})
}

// UpdateWalletSeller pauses a seller, or lets them sell again. Payments
// already made finish as always.
func (o *Operations) UpdateWalletSeller(ctx context.Context, walletID, sellerID uuid.UUID, paused bool) error {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}
	event := audit_log.Event{Action: models.AuditSellerPaused, WalletID: &walletID, Target: &sellerID, After: audit_log.Fields{"paused": paused}}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.PauseSeller(ctx, db.PauseSellerParams{WalletID: walletID, ID: sellerID, Paused: paused})
	})
}
