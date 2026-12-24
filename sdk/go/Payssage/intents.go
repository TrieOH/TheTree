package payssage

import (
	"context"
	"fmt"
	"time"
	"uuid"
)

type CreateIntentRequest struct {
	SellerID    uuid.UUID `json:"seller_id"`
	Currency    string    `json:"currency"`
	AmountCents int64     `json:"amount_cents"`
	// Method and Buyer say how it's paid and by whom. Card goes with
	// PaymentMethodCard.
	Method      PaymentMethod      `json:"method,omitempty"`
	Buyer       *Buyer             `json:"buyer,omitempty"`
	Card        *Card              `json:"card,omitempty"`
	Items       []Item             `json:"items,omitempty"`
	MercadoPago *MercadoPagoExtras `json:"mercadopago,omitempty"`
	// ExpiresAt is the deadline: Payssage cancels the payment then.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	// CheckoutProviderData is the payment in MercadoPago's own words.
	//
	// Deprecated: use Method, Buyer and Card.
	CheckoutProviderData map[string]any `json:"checkout_provider_data,omitempty"`
	// Donation is money given with no order behind it: the wallet takes no cut.
	Donation   bool           `json:"donation,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	ExternalID *string        `json:"external_id,omitempty"`
	Group      *GroupRef      `json:"group,omitempty"`
	// Deprecated: use Group.
	ExternalGroup *string `json:"external_group,omitempty"`
}

// Checkout starts a checkout: creates a payment intent against the wallet
// for the given seller, currency, and amount. The provider handles the
// payment out-of-band and reports the result via webhook. Pix returns its
// code in Intent.Pix. A card can come back succeeded, rejected (see
// NextSteps), in review, or with a NextAction.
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
