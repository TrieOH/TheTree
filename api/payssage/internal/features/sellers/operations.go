package sellers

import (
	"context"
	"errors"
	"payssage/errs"
	"payssage/internal/apps"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/seal"
	"payssage/internal/sqlc"
	"payssage/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Deps struct {
	DB    *sqlc.DB
	Apps  *apps.Apps
	Vault *seal.Vault
	Authz *authz.Service
	Tx    database.TxRunner
	Audit *audit.Log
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
	return o.DB.ListSellersByWallet(ctx, sqlc.ListSellersByWalletParams{WalletID: wallet.ID, Sandbox: app.Sandbox, CollectorID: app.CollectorID, GroupID: groupID})
}

// UpdateWalletSeller pauses a seller, or lets them sell again. Payments
// already made finish as always.
func (o *Operations) UpdateWalletSeller(ctx context.Context, walletID, sellerID uuid.UUID, paused bool) error {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}
	event := audit.Event{Action: models.AuditSellerPaused, WalletID: &walletID, Target: &sellerID, After: audit.Fields{"paused": paused}}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.PauseSeller(ctx, sqlc.PauseSellerParams{WalletID: walletID, ID: sellerID, Paused: paused})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	return err
}
