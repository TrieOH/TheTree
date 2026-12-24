package sellers

import (
	"context"
	"errors"
	"payssage/errs"
	"payssage/internal/apps"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"
)

type Deps struct {
	Sellers ports.SellerRepo
	Wallets ports.WalletRepo
	Apps    *apps.Apps
	Authz   *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListWalletSellers(ctx context.Context, walletID uuid.UUID, groupID *string) ([]models.Seller, error) {
	wallet, err := o.Wallets.GetByID(ctx, walletID)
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
	return o.Sellers.ListByGroup(ctx, wallet.ID, app.AppKey, groupID)
}
