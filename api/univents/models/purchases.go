package models

import (
	"time"
	"uuid"
)

type PurchaseStatus string

const (
	PurchaseStatusPending   PurchaseStatus = "pending"
	PurchaseStatusApproved  PurchaseStatus = "approved"
	PurchaseStatusExpired   PurchaseStatus = "expired"
	PurchaseStatusCancelled PurchaseStatus = "cancelled"
	PurchaseStatusFailed    PurchaseStatus = "failed"
	PurchaseStatusRejected  PurchaseStatus = "rejected"
	// PurchaseStatusRefunded: an approved order whose payment was reversed
	// (webhook-confirmed via payment.refunded, refund plan slice 3).
	PurchaseStatusRefunded PurchaseStatus = "refunded"
)

type PurchaseItemType string

const (
	PurchaseItemTypeTicket  PurchaseItemType = "ticket"
	PurchaseItemTypeProduct PurchaseItemType = "product"
	// PurchaseItemTypeProgramOccurrence is never bought (programs aren't
	// sold); it labels occurrence capacity in the store's availability.
	PurchaseItemTypeProgramOccurrence PurchaseItemType = "program_occurrence"
)

// Purchase is one Edition-scoped order (tickets and products),
// created at checkout. `PayssageIntentID` is the correlation key — the
// webhook receiver matches on it, never on a provider-specific id (D2).
// `purchase_items` is the availability ledger; materialized rows
// (registrations/product_purchases) follow it in the
// same tx (D4) and are flipped on approve/cancel/expire.
type Purchase struct {
	ID               uuid.UUID      `json:"id"`
	EditionID        uuid.UUID      `json:"edition_id"`
	PurchaserID      uuid.UUID      `json:"purchaser_id"`
	Status           PurchaseStatus `json:"status"`
	StatusReason     *string        `json:"status_reason"`
	TotalCents       int64          `json:"total_cents"`
	Currency         string         `json:"currency"`
	PaymentMethod    *string        `json:"payment_method"`
	PayssageSellerID *uuid.UUID     `json:"payssage_seller_id"`
	PayssageIntentID *uuid.UUID     `json:"payssage_intent_id"`
	// PayerEmail is the person the payment provider will refund — the
	// checkout's payer email (refund plan B3), surfaced by the organizer
	// orders read. Null for free orders.
	PayerEmail   *string    `json:"payer_email,omitempty"`
	QRCode       *string    `json:"qr_code"`
	QRCodeBase64 *string    `json:"qr_code_base64"`
	ExpiresAt    time.Time  `json:"expires_at"`
	RiverJobID   *int64     `json:"river_job_id"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    *time.Time `json:"updated_at"`
	DeletedAt    *time.Time `json:"deleted_at"`
}

type PurchaseItem struct {
	ID                uuid.UUID        `json:"id"`
	PurchaseID        uuid.UUID        `json:"purchase_id"`
	ItemType          PurchaseItemType `json:"item_type"`
	ItemID            uuid.UUID        `json:"item_id"`
	Quantity          int              `json:"quantity"`
	UnitPriceCents    int64            `json:"unit_price_cents"`
	RegistrationID    *uuid.UUID       `json:"registration_id"`
	ProductPurchaseID *uuid.UUID       `json:"product_purchase_id"`
}

// WsToken is a one-time handshake token for the per-purchase WebSocket
// (split 6): it proves prior REST auth for this purchase and nothing more.
// Stored as a SHA-256 hash; short-lived (10min) and single-use.
type WsToken struct {
	ID         uuid.UUID  `json:"id"`
	PurchaseID uuid.UUID  `json:"purchase_id"`
	UserID     uuid.UUID  `json:"user_id"`
	TokenHash  string     `json:"token_hash"`
	ExpiresAt  time.Time  `json:"expires_at"`
	UsedAt     *time.Time `json:"used_at"`
}

// WsTokenView is getWsToken's answer: the raw one-time token, returned
// only this once, and when it expires.
type WsTokenView struct {
	ExpiresAt time.Time `json:"expires_at"`
	Token     string    `json:"token"`
}

// ItemAvailability is one purchasable item's stock position:
// available = base - reserved; nil base = unlimited.
type ItemAvailability struct {
	ItemType         PurchaseItemType `json:"item_type"`
	ItemID           uuid.UUID        `json:"item_id"`
	BaseQuantity     *int             `json:"base_quantity"`
	ReservedQuantity int64            `json:"reserved_quantity"`
}

// CreateCheckoutRequest is the createEditionCheckout body: the cart plus the
// payment details. It mirrors the spec's CreateCheckoutRequest, validate tags
// included.
type CreateCheckoutRequest struct {
	CardToken       *string                `json:"card_token"`
	Installments    *int                   `json:"installments"`
	IssuerID        *string                `json:"issuer_id"`
	Items           []CheckoutItem         `json:"items"                    validate:"required,min=1"`
	Payer           *CheckoutPayer         `json:"payer,omitempty"`
	PaymentMethod   *CheckoutPaymentMethod `json:"payment_method,omitempty"`
	PaymentMethodID *string                `json:"payment_method_id"`
}

// CheckoutItem is one requested cart line of a CreateCheckoutRequest.
type CheckoutItem struct {
	Attendee *CheckoutAttendee `json:"attendee,omitempty"`
	ItemID   uuid.UUID         `json:"item_id"`
	ItemType PurchaseItemType  `json:"item_type"`
	Quantity int               `json:"quantity"           validate:"min=1"`
}

// CheckoutPayer is the payer identity a CreateCheckoutRequest passes through
// to the provider.
type CheckoutPayer struct {
	Email                string `json:"email"                 validate:"required,email"`
	IdentificationNumber string `json:"identification_number" validate:"required"`
	IdentificationType   string `json:"identification_type"   validate:"required"`
}

// CheckoutAttendee is the person a ticket line of a CreateCheckoutRequest is
// assigned to.
type CheckoutAttendee struct {
	Email  string     `json:"email"   validate:"required,email"`
	Name   string     `json:"name"    validate:"required"`
	UserID *uuid.UUID `json:"user_id"`
}

// PurchaseItemView is one purchase line as the API returns it.
type PurchaseItemView struct {
	ItemID         uuid.UUID        `json:"item_id"`
	ItemType       PurchaseItemType `json:"item_type"`
	Quantity       int              `json:"quantity"`
	UnitPriceCents int64            `json:"unit_price_cents"`
}

// PurchaseView is a purchase with its items as the API returns it: the
// shared read shape of listMyPurchases and refundPurchase.
type PurchaseView struct {
	CreatedAt        *time.Time         `json:"created_at,omitempty"`
	Currency         string             `json:"currency"`
	EditionID        uuid.UUID          `json:"edition_id"`
	ExpiresAt        time.Time          `json:"expires_at"`
	Items            []PurchaseItemView `json:"items"`
	PayerEmail       *string            `json:"payer_email"`
	PaymentMethod    *string            `json:"payment_method"`
	PayssageIntentID *uuid.UUID         `json:"payssage_intent_id"`
	PurchaseID       uuid.UUID          `json:"purchase_id"`
	QRCode           *string            `json:"qr_code"`
	QRCodeBase64     *string            `json:"qr_code_base64"`
	Status           PurchaseStatus     `json:"status"`
	StatusReason     *string            `json:"status_reason"`
	TotalCents       int64              `json:"total_cents"`
}

// CheckoutResultView is the createEditionCheckout response: the created
// purchase plus the one-time WS handshake token.
type CheckoutResultView struct {
	CreatedAt        *time.Time         `json:"created_at,omitempty"`
	Currency         string             `json:"currency"`
	EditionID        uuid.UUID          `json:"edition_id"`
	ExpiresAt        time.Time          `json:"expires_at"`
	Items            []PurchaseItemView `json:"items"`
	PayerEmail       *string            `json:"payer_email"`
	PaymentMethod    *string            `json:"payment_method"`
	PayssageIntentID *uuid.UUID         `json:"payssage_intent_id"`
	PurchaseID       uuid.UUID          `json:"purchase_id"`
	QRCode           *string            `json:"qr_code"`
	QRCodeBase64     *string            `json:"qr_code_base64"`
	Status           PurchaseStatus     `json:"status"`
	StatusReason     *string            `json:"status_reason"`
	TotalCents       int64              `json:"total_cents"`
	WsToken          string             `json:"ws_token"`
	WsTokenExpiresAt *time.Time         `json:"ws_token_expires_at,omitempty"`
}

// CheckoutView is the getCheckout response: the purchase plus the intent's
// current status.
type CheckoutView struct {
	CreatedAt        *time.Time         `json:"created_at,omitempty"`
	Currency         string             `json:"currency"`
	EditionID        uuid.UUID          `json:"edition_id"`
	ExpiresAt        time.Time          `json:"expires_at"`
	IntentStatus     *string            `json:"intent_status"`
	Items            []PurchaseItemView `json:"items"`
	PayerEmail       *string            `json:"payer_email"`
	PaymentMethod    *string            `json:"payment_method"`
	PayssageIntentID *uuid.UUID         `json:"payssage_intent_id"`
	PurchaseID       uuid.UUID          `json:"purchase_id"`
	QRCode           *string            `json:"qr_code"`
	QRCodeBase64     *string            `json:"qr_code_base64"`
	Status           PurchaseStatus     `json:"status"`
	StatusReason     *string            `json:"status_reason"`
	TotalCents       int64              `json:"total_cents"`
}

// EditionPurchaseView is one purchase in the organizer orders read, with its
// items and ticket attendees.
type EditionPurchaseView struct {
	Attendees        []PurchaseAttendeeView `json:"attendees"`
	CreatedAt        *time.Time             `json:"created_at,omitempty"`
	Currency         string                 `json:"currency"`
	EditionID        uuid.UUID              `json:"edition_id"`
	Items            []PurchaseItemView     `json:"items"`
	PayerEmail       *string                `json:"payer_email"`
	PaymentMethod    *string                `json:"payment_method"`
	PayssageIntentID *uuid.UUID             `json:"payssage_intent_id"`
	PurchaseID       uuid.UUID              `json:"purchase_id"`
	Status           PurchaseStatus         `json:"status"`
	StatusReason     *string                `json:"status_reason"`
	TotalCents       int64                  `json:"total_cents"`
}

// PurchaseAttendeeView is one person a ticket line was assigned to.
type PurchaseAttendeeView struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}
