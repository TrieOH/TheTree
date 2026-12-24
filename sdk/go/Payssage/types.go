package payssage

import (
	"encoding/json"
	"time"
	"uuid"
)

type Wallet struct {
	ID             uuid.UUID  `json:"id"`
	OwnerID        uuid.UUID  `json:"owner_id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	Name           string     `json:"name"`
	Sandbox        bool       `json:"sandbox"`
	FeeBps         int        `json:"fee_bps"`
	CreatedAt      time.Time  `json:"created_at"`
}

type Seller struct {
	ID             uuid.UUID  `json:"id"`
	WalletID       uuid.UUID  `json:"wallet_id"`
	Provider       string     `json:"provider"`
	ProviderUserID string     `json:"provider_user_id"`
	CreatedAt      time.Time  `json:"created_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
	// Connected is whether the wallet can take payments for this seller now.
	Connected bool `json:"connected"`
	Sandbox   bool `json:"sandbox"`
	// Paused sellers take no new payments.
	Paused bool `json:"paused"`
	// PublicKey is what the provider's card form needs in the browser.
	PublicKey string `json:"public_key"`
}

// ConnectedSeller is a seller with the Reference its connection was started
// with.
type ConnectedSeller struct {
	Seller

	Reference string `json:"reference"`
}

type Intent struct {
	ID           uuid.UUID        `json:"id"`
	WalletID     uuid.UUID        `json:"wallet_id"`
	SellerID     uuid.UUID        `json:"seller_id"`
	CollectorID  *uuid.UUID       `json:"collector_id"`
	AmountCents  int64            `json:"amount_cents"`
	Currency     string           `json:"currency"`
	Sandbox      bool             `json:"sandbox"`
	Provider     string           `json:"provider"`
	Status       IntentStatus     `json:"status"`
	StatusDetail *string          `json:"status_detail"`
	ProviderData json.RawMessage  `json:"provider_data"`
	Metadata     *json.RawMessage `json:"metadata"`
	ExternalID   *string          `json:"external_id,omitempty"`
	GroupID      *string          `json:"group_id"`
	// Deprecated: use GroupID.
	ExternalGroup *string   `json:"external_group,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	Method *PaymentMethod `json:"method"`
	// Pix and NextAction are what to show the buyer, while there is something
	// to do.
	Pix        *Pix        `json:"pix"`
	NextAction *NextAction `json:"next_action"`
	// NextSteps is what to offer after a refused card, the best first.
	NextSteps     []RefusalStep `json:"next_steps"`
	Items         []Item        `json:"items"`
	RefundedCents int64         `json:"refunded_cents"`
	ExpiresAt     *time.Time    `json:"expires_at"`
	PaidAt        *time.Time    `json:"paid_at"`
	Late          bool          `json:"late"`
	Unfollowed    bool          `json:"unfollowed"`
	Donation      bool          `json:"donation"`
	// SandboxURL is the page to pick what happens to a sandbox payment.
	SandboxURL       string `json:"sandbox_url"`
	FeeCents         int64  `json:"fee_cents"`
	FeeReceivedCents *int64 `json:"fee_received_cents"`
	FeeRefundedCents int64  `json:"fee_refunded_cents"`
}

type PaymentMethod string

const (
	PaymentMethodPix  PaymentMethod = "pix"
	PaymentMethodCard PaymentMethod = "card"
)

type Pix struct {
	QRCode       string     `json:"qr_code"`
	QRCodeBase64 string     `json:"qr_code_base64"`
	ExpiresAt    *time.Time `json:"expires_at"`
}

// NextAction is the bank's page for 3-D Secure: show URL, sending Data to it
// as a form when there is any.
type NextAction struct {
	Type string            `json:"type"`
	URL  string            `json:"url"`
	Data map[string]string `json:"data"`
}

type RefusalStep string

const (
	RefusalCheckDetails   RefusalStep = "check_details"
	RefusalTryAnotherCard RefusalStep = "try_another_card"
	RefusalOfferPix       RefusalStep = "offer_pix"
)

// Buyer is who pays. Send as much as you have: the provider's fraud check
// uses it, and Payssage never saves it.
type Buyer struct {
	Name          string        `json:"name,omitempty"`
	Email         string        `json:"email"`
	Document      string        `json:"document"` // CPF or CNPJ
	Phone         string        `json:"phone,omitempty"`
	Address       *BuyerAddress `json:"address,omitempty"`
	CustomerSince *time.Time    `json:"customer_since,omitempty"`
	IP            string        `json:"ip,omitempty"`
}

type BuyerAddress struct {
	PostalCode string `json:"postal_code,omitempty"`
	Street     string `json:"street,omitempty"`
	Number     string `json:"number,omitempty"`
	District   string `json:"district,omitempty"`
	City       string `json:"city,omitempty"`
	State      string `json:"state,omitempty"`
}

// Card is the one-time token from the provider's own form.
type Card struct {
	Token        string `json:"token"`
	Brand        string `json:"brand,omitempty"`
	Installments int    `json:"installments,omitempty"`
	ThreeDSecure bool   `json:"three_d_secure,omitempty"`
}

// MercadoPagoExtras is what only MercadoPago asks for.
type MercadoPagoExtras struct {
	DeviceID string `json:"device_id,omitempty"`
	IssuerID string `json:"issuer_id,omitempty"`
}

type Item struct {
	// ID is Payssage's, and is what a refund names. ItemID is yours.
	ID               *uuid.UUID `json:"id,omitempty"`
	ItemID           *string    `json:"item_id,omitempty"`
	Name             string     `json:"name"`
	Quantity         int        `json:"quantity"`
	UnitPriceCents   int64      `json:"unit_price_cents"`
	RefundedQuantity int        `json:"refunded_quantity,omitempty"`
}

// GroupRef is what a payment belongs to, like an event, by your own ID. It is
// created if the wallet doesn't have it yet.
type GroupRef struct {
	ID    string `json:"id"`
	Label string `json:"label,omitempty"`
}

type RefundItem struct {
	ItemID   uuid.UUID `json:"item_id"`
	Quantity int       `json:"quantity"`
}

type RefundRequest struct {
	AmountCents    *int64       `json:"amount_cents,omitempty"`
	Items          []RefundItem `json:"items,omitempty"`
	Reason         string       `json:"reason,omitempty"`
	IdempotencyKey string       `json:"idempotency_key"`
}

type RefundStatus string

const (
	RefundStatusPending   RefundStatus = "pending" // an event tells how it ends
	RefundStatusSucceeded RefundStatus = "succeeded"
	RefundStatusFailed    RefundStatus = "failed"
)

type Refund struct {
	ID          uuid.UUID    `json:"id"`
	IntentID    uuid.UUID    `json:"intent_id"`
	AmountCents int64        `json:"amount_cents"`
	FeeCents    int64        `json:"fee_cents"`
	Status      RefundStatus `json:"status"`
	Reason      string       `json:"reason"`
	Failure     string       `json:"failure"`
	Items       []RefundItem `json:"items"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

type Dispute struct {
	ID          uuid.UUID  `json:"id"`
	IntentID    uuid.UUID  `json:"intent_id"`
	AmountCents int64      `json:"amount_cents"`
	Status      string     `json:"status"` // opened, won or lost
	Reason      string     `json:"reason"`
	RespondBy   *time.Time `json:"respond_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type IntentStatus string

const (
	IntentStatusPending    IntentStatus = "pending"
	IntentStatusProcessing IntentStatus = "processing"
	// IntentStatusInReview is a card held for review: the buyer must wait, and
	// not pay again.
	IntentStatusInReview    IntentStatus = "in_review"
	IntentStatusSucceeded   IntentStatus = "succeeded"
	IntentStatusCancelled   IntentStatus = "cancelled"
	IntentStatusRejected    IntentStatus = "rejected"
	IntentStatusFailed      IntentStatus = "failed"
	IntentStatusRefunded    IntentStatus = "refunded"
	IntentStatusChargedBack IntentStatus = "charged_back" // a dispute the seller lost
)
