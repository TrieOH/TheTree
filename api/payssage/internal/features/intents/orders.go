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
	err := o.Authz.Payments(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return o.Intents.GetByExternalID(ctx, walletID, orderID)
}

func (o *Operations) CancelOrder(ctx context.Context, walletID uuid.UUID, orderID string) (*models.Intent, error) {
	err := o.Authz.Payments(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	intent, err := o.Intents.GetByExternalID(ctx, walletID, orderID)
	if err != nil {
		return nil, err
	}
	return o.cancel(ctx, intent)
}

func (o *Operations) RefundOrder(ctx context.Context, walletID uuid.UUID, orderID string) (*models.Intent, error) {
	err := o.Authz.Refunds(ctx, walletID)
	if err != nil {
		return nil, err
	}
	intent, err := o.Intents.GetByExternalID(ctx, walletID, orderID)
	if err != nil {
		return nil, err
	}
	return o.refund(ctx, intent)
}
