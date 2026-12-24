package intents

import (
	"context"
	"errors"
	"payssage/internal/sqlc"
	"payssage/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

// An order ID is the app's own label. It only counts inside one wallet, and
// it grants nothing: access is checked on the wallet before the order is
// looked up.

func (o *Operations) GetOrder(ctx context.Context, walletID uuid.UUID, orderID string) (*models.Intent, error) {
	err := o.Authz.Payments(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	intent, err := o.order(ctx, walletID, orderID)
	if err != nil {
		return nil, err
	}
	return o.withItems(ctx, intent)
}

func (o *Operations) CancelOrder(ctx context.Context, walletID uuid.UUID, orderID string) (*models.Intent, error) {
	err := o.Authz.Payments(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	intent, err := o.order(ctx, walletID, orderID)
	if err != nil {
		return nil, err
	}
	return o.cancel(ctx, intent)
}

func (o *Operations) CreateOrderRefund(ctx context.Context, walletID uuid.UUID, orderID string, req models.RefundRequest) (*models.Refund, error) {
	err := o.Authz.Refunds(ctx, walletID)
	if err != nil {
		return nil, err
	}
	intent, err := o.order(ctx, walletID, orderID)
	if err != nil {
		return nil, err
	}
	return o.requestRefund(ctx, intent, req)
}

// order looks on the side the wallet is on first, and then on the other one:
// what was open before a switch still finishes normally.
func (o *Operations) order(ctx context.Context, walletID uuid.UUID, orderID string) (*models.Intent, error) {
	wallet, err := o.DB.GetWalletByID(ctx, walletID)
	if err != nil {
		return nil, err
	}
	intent, err := o.DB.GetIntentByExternalID(ctx, sqlc.GetIntentByExternalIDParams{WalletID: walletID, Sandbox: wallet.Sandbox, ExternalID: orderID})
	if errors.Is(err, database.ErrNotFound) {
		return o.DB.GetIntentByExternalID(ctx, sqlc.GetIntentByExternalIDParams{WalletID: walletID, Sandbox: !wallet.Sandbox, ExternalID: orderID})
	}
	return intent, err
}
