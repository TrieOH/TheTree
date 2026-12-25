package models

import (
	"github.com/TrieOH/ts/kit/values"

	"time"
	"uuid"
)

// @ Lifecycle of a purchase (D4). `pending` is a reservation; the webhook
// @ receiver (split 4) approves, the expiry worker (split 7) expires, and a
// @ failed/rejected payment lands in `failed`/`rejected` — distinct from
// @ `cancelled`, which is reserved for the customer (or the seller) cancelling
// @ an order. `refunded` (refund plan slice 3) is an approved order whose
// @ payment was reversed, webhook-confirmed via `payment.refunded`.
type PurchaseStatus string

const (
	PurchaseStatusPending   PurchaseStatus = "pending"
	PurchaseStatusApproved  PurchaseStatus = "approved"
	PurchaseStatusExpired   PurchaseStatus = "expired"
	PurchaseStatusCancelled PurchaseStatus = "cancelled"
	PurchaseStatusFailed    PurchaseStatus = "failed"
	PurchaseStatusRejected  PurchaseStatus = "rejected"
	PurchaseStatusRefunded  PurchaseStatus = "refunded"
)

// @ What kind of item it is. Programs aren't sold: people join them through
// @ the free sign-up, so only the store's stock lists them.
type PurchaseItemType string

const (
	PurchaseItemTypeTicket  PurchaseItemType = "ticket"
	PurchaseItemTypeProduct PurchaseItemType = "product"
	// PurchaseItemTypeProgramOccurrence is never bought (programs aren't
	// sold); it labels occurrence capacity in the store's availability.
	PurchaseItemTypeProgramOccurrence PurchaseItemType = "program_occurrence"
)

// Purchase is one Edition-scoped order (tickets and products). PayssageIntentID
// is the webhook correlation key (never a provider-specific ID). purchase_items
// is the availability ledger; materialized rows (registrations,
// product_purchases) commit in the same tx and flip on approve/cancel/expire.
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
	PayerEmail       *string        `json:"payer_email,omitempty"`
	QRCode           *string        `json:"qr_code"`
	QRCodeBase64     *string        `json:"qr_code_base64"`
	ExpiresAt        time.Time      `json:"expires_at"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        *time.Time     `json:"updated_at"`
	DeletedAt        *time.Time     `json:"deleted_at"`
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

// WsToken is a one-time handshake token for the per-purchase WebSocket.
// Stored as a SHA-256 hash; short-lived (10min) and single-use.
type WsToken struct {
	ID         uuid.UUID  `json:"id"`
	PurchaseID uuid.UUID  `json:"purchase_id"`
	UserID     uuid.UUID  `json:"user_id"`
	TokenHash  string     `json:"token_hash"`
	ExpiresAt  time.Time  `json:"expires_at"`
	UsedAt     *time.Time `json:"used_at"`
}

// @ A one-time WebSocket handshake token for one purchase (split 6):
// @ the raw value is returned exactly once here and stored only as its
// @ SHA-256 hash, valid 10 minutes, consumed by the first
// @ `WS /ws?token=...` handshake. The front re-requests before
// @ `expires_at` when it needs to reconnect.
type WsTokenView struct {
	// @ When the token stops being valid.
	ExpiresAt time.Time `json:"expires_at"`
	// @ The one-time token — pass to `WS /ws?token=...`.
	Token string `json:"token"`
}

// ItemAvailability is one purchasable item's stock position:
// available = base - reserved; nil base = unlimited.
type ItemAvailability struct {
	ItemType         PurchaseItemType `json:"item_type"`
	ItemID           uuid.UUID        `json:"item_id"`
	BaseQuantity     *int             `json:"base_quantity"`
	ReservedQuantity int64            `json:"reserved_quantity"`
}

// @ The cart + payment request (split 7). Prices are never trusted from
// @ the client — the server recomputes them from the DB. For cards,
// @ `payment_method_id` comes from the front's MercadoPago tokenization
// @ (visa/master/...); for pix the server derives `pix` (no
// @ tokenization). `card_token` is required for cards; `installments`
// @ defaults to 1 when omitted.
type CreateCheckoutRequest struct {
	// @ MercadoPago card token from the front's SDK tokenization; required for cards.
	CardToken *string `json:"card_token"`
	// @ Card installments; defaults to 1 when omitted.
	Installments *int `json:"installments" validate:"omitempty,min=1"`
	// @ MP issuing bank id from the front's card tokenization (cardForm); optional,
	// @ cards only.
	IssuerID      *string                `json:"issuer_id"`
	Items         []CheckoutItem         `json:"items"                    validate:"required,min=1"`
	Payer         *CheckoutPayer         `json:"payer,omitempty"`
	PaymentMethod *CheckoutPaymentMethod `json:"payment_method,omitempty" example:"pix"`
	// @ From the front's MP tokenization (cards only); pix is derived server-side.
	PaymentMethodID *string `json:"payment_method_id"`
}

// @ One requested cart line. Ticket lines are one-per-person: `quantity` is fixed
// @ at 1 and `attendee` carries the assigned person (self or gifted). Product
// @ lines carry quantity and no attendee.
type CheckoutItem struct {
	// @ Required on ticket lines (the person the ticket is assigned to).
	Attendee *CheckoutAttendee `json:"attendee,omitempty"`
	ItemID   uuid.UUID         `json:"item_id"            validate:"required"                      example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	ItemType PurchaseItemType  `json:"item_type"          validate:"required,oneof=ticket product" example:"ticket"`
	// @ Product lines may exceed 1; ticket lines must be 1.
	Quantity int `json:"quantity" validate:"min=1" example:"1"`
}

// @ Payer identity passed through to the provider (MercadoPago requires email +
// @ CPF/CNPJ identification).
type CheckoutPayer struct {
	Email                values.Email `json:"email"                 validate:"required" example:"buyer@example.com"`
	IdentificationNumber string       `json:"identification_number" validate:"required" example:"12345678900"`
	// @ e.g. CPF, CNPJ.
	IdentificationType string `json:"identification_type" validate:"required" example:"CPF"`
}

// @ One person a ticket unit is assigned to — the purchaser themselves or
// @ a gifted recipient. `email` is always required; `user_id` is optional
// @ and, when present, must belong to the email (the server resolves the
// @ email against IdentityX and verifies the pair — a mismatch is 400).
// @ An attendee without a `user_id` is a gift to someone with no account
// @ yet: the server looks the email up and ties the actor id when the
// @ account exists, otherwise the ticket stays email-only until the
// @ recipient creates an account under that email.
type CheckoutAttendee struct {
	Email  values.Email `json:"email"   validate:"required"                            example:"buyer@example.com"`
	Name   string       `json:"name"    validate:"required"                            example:"Jane Doe"`
	UserID *uuid.UUID   `json:"user_id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
}

// @ One line of a purchase — a reserved/ordered item; `purchase_items` is the
// @ availability ledger (D4).
type PurchaseItemView struct {
	ItemID   uuid.UUID        `json:"item_id"`
	ItemType PurchaseItemType `json:"item_type" validate:"oneof=ticket product"`
	// @ How many units of this item the purchase holds.
	Quantity int `json:"quantity" validate:"min=1"`
	// @ Server-computed unit price at checkout, in cents.
	UnitPriceCents int64 `json:"unit_price_cents"`
}

// @ One purchase with its items — the shared read shape (used by
// @ `listMyPurchases` and, plus `intent_status`, by `getCheckout`).
// @ Mirrors the split-6 WS snapshot and split-7 checkout response so the
// @ front treats resume == snapshot == checkout uniformly.
type PurchaseView struct {
	CreatedAt *time.Time `json:"created_at,omitempty"`
	Currency  string     `json:"currency"`
	EditionID uuid.UUID  `json:"edition_id"`
	// @ Reservation deadline (checkout time + 10:01, split 7).
	ExpiresAt time.Time          `json:"expires_at"`
	Items     []PurchaseItemView `json:"items"`
	// @ The checkout payer's email — the person the payment provider will refund
	// @ (refund plan B3). Surfaced on the organizer orders read. Null for free orders.
	PayerEmail    *string `json:"payer_email"`
	PaymentMethod *string `json:"payment_method"`
	// @ The Payssage intent correlation key (D2). Null for free orders and
	// @ pre-checkout seeds.
	PayssageIntentID *uuid.UUID     `json:"payssage_intent_id"`
	PurchaseID       uuid.UUID      `json:"purchase_id"`
	QRCode           *string        `json:"qr_code"`
	QRCodeBase64     *string        `json:"qr_code_base64"`
	Status           PurchaseStatus `json:"status"`
	// @ Why the purchase is in its current status (e.g. `refunded_after_expiry`, D1).
	StatusReason *string `json:"status_reason"`
	TotalCents   int64   `json:"total_cents"`
}

// CheckoutResultView is the created purchase plus the one-time WS handshake
// token, so the front can open the socket immediately.
type CheckoutResultView struct {
	PurchaseView

	// @ One-time WS handshake token; pass to `WS /ws?token=...`.
	WsToken string `json:"ws_token"`
	// @ When `ws_token` stops being valid.
	WsTokenExpiresAt *time.Time `json:"ws_token_expires_at,omitempty"`
}

type CheckoutView struct {
	PurchaseView

	// @ The Payssage intent's current status (pending/processing/
	// @ succeeded/cancelled/rejected/failed/refunded). Present only
	// @ when the purchase is pending and has an intent; best-effort —
	// @ omitted when Payssage is unreachable.
	IntentStatus *string `json:"intent_status"`
}

// @ One purchase in the organizer orders read (refund plan B3): the
// @ shared purchase fields plus its items and the ticket attendees.
// @ `payer_email` identifies who the payment provider will refund;
// @ attendees are the people the tickets were assigned to.
type EditionPurchaseView struct {
	Attendees        []PurchaseAttendeeView `json:"attendees"`
	CreatedAt        *time.Time             `json:"created_at,omitempty"`
	Currency         string                 `json:"currency"`
	EditionID        uuid.UUID              `json:"edition_id"`
	ExpiresAt        time.Time              `json:"expires_at"`
	Items            []PurchaseItemView     `json:"items"`
	PayerEmail       *string                `json:"payer_email"`
	PaymentMethod    *string                `json:"payment_method"`
	PayssageIntentID *uuid.UUID             `json:"payssage_intent_id"`
	PurchaseID       uuid.UUID              `json:"purchase_id"`
	Status           PurchaseStatus         `json:"status"`
	StatusReason     *string                `json:"status_reason"`
	TotalCents       int64                  `json:"total_cents"`
}

// @ One person a ticket line was assigned to (from the registration).
type PurchaseAttendeeView struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}
