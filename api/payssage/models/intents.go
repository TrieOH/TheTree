package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type Intent struct {
	ID          uuid.UUID  `json:"id"`
	WalletID    uuid.UUID  `json:"wallet_id"`
	SellerID    uuid.UUID  `json:"seller_id"`
	CollectorID *uuid.UUID `json:"collector_id"`
	AmountCents int64      `json:"amount_cents"`
	Currency    string     `json:"currency"`
	Sandbox     bool       `json:"sandbox"`
	// SandboxURL is the page where a person picks what happens to a sandbox
	// payment.
	SandboxURL   string              `json:"sandbox_url,omitempty"`
	Provider     string              `json:"provider"`
	Status       IntentStatus        `json:"status"`
	StatusDetail *IntentStatusDetail `json:"status_detail"`
	ProviderData json.RawMessage     `json:"provider_data"`
	Metadata     *json.RawMessage    `json:"metadata"`
	// Method is nil on payments from before it was recorded.
	Method *PaymentMethod `json:"method"`
	// Pix and NextAction are what to show the buyer, while there is something
	// to do. NextSteps is what to offer after a refused card.
	Pix        *Pix          `json:"pix"`
	NextAction *NextAction   `json:"next_action"`
	NextSteps  []RefusalStep `json:"next_steps,omitempty"`
	// Items are only filled in when one payment is read.
	Items         []Item `json:"items,omitempty"`
	RefundedCents int64  `json:"refunded_cents"`
	// Unfollowed is a payment whose seller left while it was open.
	Unfollowed bool `json:"unfollowed"`
	// Donation is money given with no order behind it. The wallet takes no cut.
	Donation bool `json:"donation"`
	// ProviderRefunds are the refunds the provider lists, on their way to
	// Settle.
	ProviderRefunds []ProviderRefund `json:"-"`
	// ProviderDispute is the dispute the provider tells about, on its way to
	// Settle too.
	ProviderDispute *Dispute `json:"-"`
	// ExternalID is the app's own order ID. ExternalGroup is GroupID, by the
	// name Univents knows.
	ExternalID    *string `json:"external_id,omitempty"`
	ExternalGroup *string `json:"external_group,omitempty"`
	// GroupID is the app's own ID for the group the payment is in.
	GroupID *string `json:"group_id"`
	// FeeBps and FeeCents are the wallet's cut when the payment was made.
	// FeeReceivedCents is what the provider really paid us of it, nil until
	// it says, and FeeRefundedCents what went back with refunds.
	FeeBps           *int   `json:"fee_bps"`
	FeeCents         int64  `json:"fee_cents"`
	FeeReceivedCents *int64 `json:"fee_received_cents"`
	FeeRefundedCents int64  `json:"fee_refunded_cents"`
	// ExpiresAt is the deadline. At it, Payssage cancels the payment at the
	// provider. Late is a payment that still got through after it.
	ExpiresAt *time.Time `json:"expires_at"`
	PaidAt    *time.Time `json:"paid_at"`
	Late      bool       `json:"late"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// SetNextSteps fills in what to offer after a refused card.
func (i *Intent) SetNextSteps() {
	if i.Status == IntentStatusRejected {
		i.NextSteps = refusalSteps(i.StatusDetail)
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

type CreateIntentInput struct {
	WalletID    uuid.UUID
	SellerID    uuid.UUID
	Currency    string
	AmountCents int64
	Charge      *Charge
	ExpiresAt   *time.Time
	Donation    bool
	Metadata    *json.RawMessage
	ExternalID  *string
	Group       *GroupRef
}

type CheckoutRequest struct {
	WalletID             uuid.UUID
	SellerID             uuid.UUID
	Currency             string
	AmountCents          int64
	CheckoutProviderData *map[string]any
	Method               *PaymentMethod
	Buyer                *Buyer
	Card                 *Card
	Items                *[]Item
	MercadoPago          *MercadoPagoExtras
	Donation             *bool
	Group                *GroupRef
	Metadata             *map[string]any
	ExpiresAt            *time.Time
	ExternalID           *string
	ExternalGroup        *string
}

type HardCreateIntentRequest struct {
	WalletID      uuid.UUID
	SellerID      uuid.UUID
	CollectorID   *uuid.UUID
	AmountCents   int64
	Currency      string
	Sandbox       *bool
	Provider      string
	Status        IntentStatus
	ProviderData  *map[string]any
	Metadata      *map[string]any
	ExternalID    *string
	ExternalGroup *string
}

type HardCreateIntentInput struct {
	WalletID      uuid.UUID        `json:"wallet_id"`
	SellerID      uuid.UUID        `json:"seller_id"`
	CollectorID   *uuid.UUID       `json:"collector_id"`
	AmountCents   int64            `json:"amount_cents"`
	Currency      string           `json:"currency"`
	Sandbox       bool             `json:"sandbox"`
	Provider      string           `json:"provider"`
	Status        IntentStatus     `json:"status"`
	ProviderData  json.RawMessage  `json:"provider_data"`
	Metadata      *json.RawMessage `json:"metadata"`
	ExternalID    *string          `json:"external_id"`
	ExternalGroup *string          `json:"external_group"`
}
