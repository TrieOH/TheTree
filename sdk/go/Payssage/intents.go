package payssage

import (
	"context"
	"fmt"
	"uuid"
)

type CreateIntentRequest struct {
	SellerID             uuid.UUID      `json:"seller_id"`
	Currency             string         `json:"currency"`
	AmountCents          int64          `json:"amount_cents"`
	CheckoutProviderData map[string]any `json:"checkout_provider_data,omitempty"`
	Metadata             map[string]any `json:"metadata,omitempty"`
	ExternalID           *string        `json:"external_id,omitempty"`
	ExternalGroup        *string        `json:"external_group,omitempty"`
}

// Checkout starts a checkout: creates a payment intent against the wallet
// for the given seller, currency, and amount. The provider handles the
// payment out-of-band and reports the result via webhook. Pix returns the QR
// in `Intent.ProviderData`; cards charge synchronously (the intent comes
// back `succeeded`).
func (c *Client) Checkout(ctx context.Context, walletID uuid.UUID, req CreateIntentRequest) (*Intent, error) {
	var out Intent
	err := c.do(ctx, "POST", fmt.Sprintf("/wallets/%s/intents", walletID), req, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetIntent(ctx context.Context, intentID uuid.UUID) (*Intent, error) {
	var out Intent
	err := c.do(ctx, "GET", fmt.Sprintf("/intents/%s", intentID), nil, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CancelIntent(ctx context.Context, intentID uuid.UUID) (*Intent, error) {
	var out Intent
	err := c.do(ctx, "POST", fmt.Sprintf("/intents/%s/cancel", intentID), nil, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// RefundIntent issues a full refund for a succeeded payment intent. Status
// stays succeeded until the payment.refunded webhook confirms it.
func (c *Client) RefundIntent(ctx context.Context, intentID uuid.UUID) (*Intent, error) {
	var out Intent
	err := c.do(ctx, "POST", fmt.Sprintf("/intents/%s/refund", intentID), nil, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}
