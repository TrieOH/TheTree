package models

import (
	"encoding/json"
	"time"
	"uuid"
)

// @ A payment attempt (checkout). `amount_cents` is the amount in
// @ integer cents. `provider_data` carries provider-specific intent
// @ data (e.g. MercadoPago order/transaction ids, PIX QR codes).
type Intent struct {
	ID          uuid.UUID  `json:"id"`
	WalletID    uuid.UUID  `json:"wallet_id"`
	SellerID    uuid.UUID  `json:"seller_id"`
	CollectorID *uuid.UUID `json:"collector_id"`
	// @ Amount in integer cents.
	AmountCents int64 `json:"amount_cents"`
	// @ ISO 4217 currency code (e.g. `BRL`).
	Currency string `json:"currency"`
	// @ The side the payment was made on. It never changes, even when the wallet is
	// @ switched.
	Sandbox bool `json:"sandbox"`
	// SandboxURL is the page where a person picks what happens to a sandbox
	// payment.
	// @ On sandbox payments, the page to pick what happens: pay the
	// @ Pix, let it expire, approve or decline the card.
	SandboxURL string `db:",optional" json:"sandbox_url,omitempty"`
	// @ Provider slug (e.g. `mercadopago`).
	Provider string       `json:"provider"`
	Status   IntentStatus `json:"status"`
	// @ Provider-reported failure/outcome detail, when present.
	StatusDetail *IntentStatusDetail `json:"status_detail"`
	// @ Provider-specific intent data (order/transaction ids, PIX QR codes, ...).
	ProviderData json.RawMessage `json:"provider_data"`
	// @ Caller-supplied metadata.
	Metadata *json.RawMessage `json:"metadata"`
	// Method is nil on payments from before it was recorded.
	// @ Null on payments from before it was recorded.
	Method *PaymentMethod `json:"method"`
	// Pix and NextAction are what to show the buyer, while there is something
	// to do. NextSteps is what to offer after a refused card.
	Pix        *Pix        `db:",optional" json:"pix"`
	NextAction *NextAction `db:",optional" json:"next_action"`
	// @ On a refused card, what to offer the buyer, the best first. It
	// @ isn't the exact reason: providers don't always tell the truth.
	NextSteps []RefusalStep `db:",optional" json:"next_steps,omitempty"`
	// Checkout is where Pix and NextAction are saved.
	Checkout *Checkout `json:"-"`
	// Items are only filled in when one payment is read.
	// @ What was in the order. Only when a single payment is read.
	Items []Item `db:",optional" json:"items,omitempty"`
	// @ What was given back so far.
	RefundedCents int64 `json:"refunded_cents"`
	// Unfollowed is a payment whose seller left while it was open.
	// @ The seller disconnected while this payment was open, so nobody
	// @ can read how it ended. Look at it on the provider's own site.
	Unfollowed bool `json:"unfollowed"`
	// @ Money given with no order behind it. The wallet takes no cut.
	Donation bool `json:"donation"`
	// ProviderRefunds are the refunds the provider lists, on their way to
	// Settle.
	ProviderRefunds []ProviderRefund `db:",optional" json:"-"`
	// ProviderDispute is the dispute the provider tells about, on its way to
	// Settle too.
	ProviderDispute *Dispute `db:",optional" json:"-"`
	// ExternalID is the app's own order ID.
	// @ Your own order ID. Left out when the checkout had none.
	ExternalID *string `json:"external_id,omitempty"`
	// GroupID is the app's own ID for the group the payment is in.
	// @ Your own ID for the group the payment is in.
	GroupID *string `json:"group_id"`
	// FeeBps and FeeCents are the wallet's cut when the payment was made.
	// FeeReceivedCents is what the provider really paid us of it, nil until
	// it says, and FeeRefundedCents what went back with refunds.
	// @ The wallet's fee when the payment was made. Null on payments from before it
	// @ was recorded.
	FeeBps *int `json:"fee_bps"`
	// @ The wallet's cut of this payment, as it was asked for.
	FeeCents int64 `json:"fee_cents"`
	// @ What the provider really paid of the cut. Null until the provider says.
	FeeReceivedCents *int64 `json:"fee_received_cents"`
	// @ The part of the cut that went back with refunds.
	FeeRefundedCents int64 `json:"fee_refunded_cents"`
	// ExpiresAt is the deadline. At it, Payssage cancels the payment at the
	// provider. Late is a payment that still got through after it.
	// @ The payment's deadline. When it passes, Payssage cancels the payment at the
	// @ provider.
	ExpiresAt *time.Time `json:"expires_at"`
	PaidAt    *time.Time `json:"paid_at"`
	// @ The payment got through after its deadline. Keep it or refund it - Payssage
	// @ never refunds by itself.
	Late      bool      `db:",optional"    json:"late"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Checkout is what the buyer still needs to see.
type Checkout struct {
	Pix        *Pix        `json:"pix,omitempty"`
	NextAction *NextAction `json:"next_action,omitempty"`
}

// Derive fills in what a saved payment says about itself: what to show the
// buyer now, what to offer after a refused card, and if it was paid late.
func (i *Intent) Derive() {
	if i.Checkout != nil {
		i.Pix, i.NextAction = i.Checkout.Pix, i.Checkout.NextAction
	}
	if i.Status == IntentStatusRejected {
		i.NextSteps = refusalSteps(i.StatusDetail)
	}
	i.Late = i.PaidAt != nil && i.ExpiresAt != nil && i.PaidAt.After(*i.ExpiresAt)
	if i.Sandbox {
		var data struct {
			SandboxURL string `json:"sandbox_url"`
		}
		_ = json.Unmarshal(i.ProviderData, &data)
		i.SandboxURL = data.SandboxURL
	}
}

// Expired reports whether the payment's deadline has passed.
func (i *Intent) Expired(now time.Time) bool {
	return i.ExpiresAt != nil && !now.Before(*i.ExpiresAt)
}

// CutMissing reports whether a real sale was paid without our cut of it.
func (i *Intent) CutMissing() bool {
	return i.Status == IntentStatusSucceeded && !i.Sandbox && i.FeeCents > 0 && (i.FeeReceivedCents == nil || *i.FeeReceivedCents == 0)
}

// TransactionID is the provider's ID of the payment, or "" while the
// provider hasn't answered with one.
func (i *Intent) TransactionID() string {
	var data struct {
		TransactionID string `json:"transaction_id"`
	}
	_ = json.Unmarshal(i.ProviderData, &data)
	return data.TransactionID
}

// Money is what the provider says the seller gets, and when. Nil until it says.
func (i *Intent) Money() (netCents *int64, releasedAt *string) {
	var data struct {
		NetCents   *int64  `json:"net_received_amount_cents"`
		ReleasedAt *string `json:"money_release_date"`
	}
	_ = json.Unmarshal(i.ProviderData, &data)
	return data.NetCents, data.ReleasedAt
}

// @ `in_review` is a card held for review by the provider. The final
// @ answer comes later, so the buyer must wait and not pay again.
// @ `charged_back` is a dispute the seller lost. A payment under
// @ dispute stays `succeeded` until then.
type IntentStatus string

const (
	IntentStatusPending    IntentStatus = "pending"
	IntentStatusProcessing IntentStatus = "processing"
	IntentStatusInReview   IntentStatus = "in_review" // a card held for review; the buyer must not pay again
	IntentStatusSucceeded  IntentStatus = "succeeded"
	IntentStatusCancelled  IntentStatus = "cancelled"
	IntentStatusRejected   IntentStatus = "rejected"
	IntentStatusFailed     IntentStatus = "failed"
	IntentStatusRefunded   IntentStatus = "refunded"
	// IntentStatusChargedBack is a dispute the seller lost: the money is gone.
	// Until then a disputed payment stays succeeded.
	IntentStatusChargedBack IntentStatus = "charged_back"
)

// Open reports whether the payment can still go either way.
func (s IntentStatus) Open() bool {
	return s == IntentStatusPending || s == IntentStatusProcessing || s == IntentStatusInReview
}

type IntentStatusDetail string

const (
	StatusDetailInsufficientFunds   IntentStatusDetail = "insufficient_funds"
	StatusDetailHighRisk            IntentStatusDetail = "high_risk"
	StatusDetailInvalidCard         IntentStatusDetail = "invalid_card"
	StatusDetailCardDisabled        IntentStatusDetail = "card_disabled"
	StatusDetailExpiredCard         IntentStatusDetail = "expired_card"
	StatusDetailInvalidSecurityCode IntentStatusDetail = "invalid_security_code"
	StatusDetailPendingReview       IntentStatusDetail = "pending_review"
	StatusDetailOther               IntentStatusDetail = "other"
)

// @ Request body for checkout. `method` and `buyer` are needed, and
// @ `card` for a card.
type CheckoutRequest struct {
	WalletID uuid.UUID `json:"-"`
	SellerID uuid.UUID `json:"seller_id" validate:"required" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	// @ ISO 4217 currency code (e.g. `BRL`).
	Currency string `json:"currency" validate:"required,iso4217" example:"BRL"`
	// @ Amount in integer cents.
	AmountCents int64          `json:"amount_cents" validate:"required,gt=0"            example:"10000"`
	Method      *PaymentMethod `json:"method"       validate:"omitempty,oneof=pix card" example:"pix"`
	Buyer       *Buyer         `json:"buyer"`
	Card        *Card          `json:"card"`
	// @ What is in the order. They must add up to `amount_cents`, and
	// @ can be refunded one by one.
	Items       *[]Item            `json:"items"       validate:"omitempty,max=500,dive"`
	MercadoPago *MercadoPagoExtras `json:"mercadopago"`
	// @ Money given with no order behind it. The wallet takes no cut,
	// @ and has to have donations turned on. The provider still takes
	// @ its own fee.
	Donation *bool           `json:"donation"`
	Group    *GroupRef       `json:"group"`
	Metadata *map[string]any `json:"metadata"`
	// @ When the payment must be done by. Payssage then cancels it at
	// @ the provider, whatever the payment method. Left out, it's the
	// @ wallet's default deadline, or 30 minutes for a Pix.
	ExpiresAt *time.Time `json:"expires_at"`
	// @ Your own order ID. It's only a label, unique to this wallet, and it comes
	// @ back in every webhook as `order_id`.
	ExternalID *string `json:"external_id" validate:"omitempty,max=200" example:"order-1234"`
}

// @ Request body for test-mode intent creation.
type HardCreateIntentRequest struct {
	WalletID     uuid.UUID       `json:"wallet_id"     validate:"required" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	SellerID     uuid.UUID       `json:"seller_id"     validate:"required" example:"3fa85f64-5717-4562-b3fc-2c963f66afa7"`
	CollectorID  *uuid.UUID      `json:"collector_id"`
	AmountCents  int64           `json:"amount_cents"  validate:"required" example:"5000"`
	Currency     string          `json:"currency"      validate:"required" example:"BRL"`
	Sandbox      *bool           `json:"sandbox"       example:"true"`
	Provider     string          `json:"provider"      validate:"required" example:"mercadopago"`
	Status       IntentStatus    `json:"status"        validate:"required" example:"succeeded"`
	ProviderData *map[string]any `json:"provider_data" example:"{}"`
	Metadata     *map[string]any `json:"metadata"`
	// @ Your own order ID.
	ExternalID *string   `json:"external_id"`
	Group      *GroupRef `json:"group"`
}
