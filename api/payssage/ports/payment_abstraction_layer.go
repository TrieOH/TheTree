package ports

import (
	"context"
	"encoding/json"
	"payssage/models"
)

// PaymentAbstractionLayer is the provider payment contract. Except for Refund,
// methods mutate intent in place (callers persist it) and must not partially
// mutate intent on error.
type PaymentAbstractionLayer interface {
	// Checkout makes the payment that charge describes and updates intent with
	// it on success. charge has the buyer in it: never save or log it.
	Checkout(ctx context.Context, intent *models.Intent, charge *models.Charge) error

	// Refresh reads the intent's payment at the provider and updates intent
	// with it. It finds a payment whose answer was lost too, and answers
	// errs.ErrNoPaymentAtProvider when there is none.
	Refresh(ctx context.Context, intent *models.Intent) error

	// CancelPendingPayment cancels a still-pending payment for intent and
	// updates intent's ProviderData, Status, and StatusDetail on success.
	CancelPendingPayment(ctx context.Context, intent *models.Intent) error

	// Refund issues a full refund for intent without mutating it, returning a
	// provider_data JSON patch to merge. Status transitions only on the
	// payment.refunded webhook (which may arrive before Refund returns).
	Refund(ctx context.Context, intent *models.Intent) (json.RawMessage, error)
}
