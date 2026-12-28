package providers

import (
	"context"
	"net/http"

	"payssage/models"
)

// Provider is one app at a payment provider.
//
// The methods that take an intent change it in place, and the caller saves it
// with Settle. When they fail, they leave it as it was.
type Provider interface {
	// StartConnect returns the provider's page to send the seller to. When the
	// provider makes the seller's account first, it returns that too, to be
	// saved before they go.
	StartConnect(ctx context.Context, start models.ConnectStart) (page string, made *models.ProviderAccount, err error)
	// FinishConnect reads the account once the seller is back, from the code
	// in the address or from the account made at the start.
	FinishConnect(ctx context.Context, code, accountID string) (*models.ProviderAccount, error)
	// Disconnect ends the seller's connection at the provider.
	Disconnect(ctx context.Context, seller *models.Seller) error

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
	// Refund asks for a saved refund, under its ID as the idempotency key, so
	// asking again never pays twice. It doesn't touch intent.
	Refund(ctx context.Context, intent *models.Intent, refund *models.Refund) (*models.ProviderRefund, error)

	// VerifySignature verifies the inbound webhook's authenticity. Must be
	// called before Parse.
	VerifySignature(ctx context.Context, r *http.Request, rawBody []byte) error
	// Parse finds what an already-verified webhook is about.
	// Providers with thin payloads (like MercadoPago) fetch full state from the
	// provider API. The caller saves the intent, with Settle.
	Parse(ctx context.Context, r *http.Request, rawBody []byte) (*models.ProviderNews, error)

	// CheckApp asks the provider if the app's ID and secret are right.
	CheckApp(ctx context.Context) error
	Capabilities() models.ProviderCapabilities
}
