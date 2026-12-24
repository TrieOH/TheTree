package intents

import (
	"context"
	"payssage/models"
	"uuid"
)

// An order ID is the app's own label. It only counts inside one wallet, and
// it grants nothing: access is checked on the wallet before the order is
// looked up.

func (o *Operations) GetOrder(ctx context.Context, walletID uuid.UUID, orderID string) (*models.Intent, error) {
	return o.order(ctx, walletID, orderID, models.OrganizationRoleMember)
}

func (o *Operations) CancelOrder(ctx context.Context, walletID uuid.UUID, orderID string) (*models.Intent, error) {
	intent, err := o.order(ctx, walletID, orderID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.cancel(ctx, intent)
}

func (o *Operations) RefundOrder(ctx context.Context, walletID uuid.UUID, orderID string) (*models.Intent, error) {
	intent, err := o.order(ctx, walletID, orderID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.refund(ctx, intent)
}

func (o *Operations) order(ctx context.Context, walletID uuid.UUID, orderID string, minRole models.OrganizationRole) (*models.Intent, error) {
	_, err := o.Authz.Wallet(ctx, walletID, minRole)
	if err != nil {
		return nil, err
	}
	return o.Intents.GetByExternalID(ctx, walletID, orderID)
}
