package models

import (
	"github.com/TrieOH/ts/kit/values"

	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

type SignatureRequestStatus string

const (
	SignatureRequestStatusPending   SignatureRequestStatus = "pending"
	SignatureRequestStatusCompleted SignatureRequestStatus = "completed"
	SignatureRequestStatusExpired   SignatureRequestStatus = "expired"
	SignatureRequestStatusCancelled SignatureRequestStatus = "cancelled"
)

// @ An approved signatory image used on certificates.
type Signature struct {
	ID              uuid.UUID  `json:"id"`
	EditionID       uuid.UUID  `json:"edition_id"`
	CreatedBy       uuid.UUID  `json:"created_by"`
	SignatoryName   string     `json:"signatory_name"`
	SignatoryTitle  *string    `json:"signatory_title"`
	SignatoryEmail  *string    `json:"signatory_email"   validate:"omitempty,email"`
	SignatoryUserID *uuid.UUID `json:"signatory_user_id"`
	ImageURL        string     `json:"image_url"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       *time.Time `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at"`
}

// @ A request for a signatory to approve a signature. Fulfillment and
// @ denial are authenticated by the request's token (see top-level
// @ docs).
type SignatureRequest struct {
	ID              uuid.UUID  `json:"id"`
	EditionID       uuid.UUID  `json:"edition_id"`
	CreatedBy       uuid.UUID  `json:"created_by"`
	SignatoryName   string     `json:"signatory_name"`
	SignatoryTitle  *string    `json:"signatory_title"`
	SignatoryEmail  *string    `json:"signatory_email"   validate:"omitempty,email"`
	SignatoryUserID *uuid.UUID `json:"signatory_user_id"`
	// @ Key guaranteeing the request is only processed once.
	IdempotencyKey uuid.UUID              `json:"idempotency_key"`
	Status         SignatureRequestStatus `json:"status"`
	// @ Reason for denial, when denied.
	StatusReason *string   `json:"status_reason"`
	ExpiresAt    time.Time `json:"expires_at"`
	// @ Signature produced by fulfillment, once completed.
	SignatureID *uuid.UUID `json:"signature_id"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at"`
}

// @ Request body for signature creation.
type AddSignatureInput struct {
	EditionID       uuid.UUID     `json:"-"`
	SignatoryName   string        `json:"signatory_name"    validate:"required,min=2,max=256" example:"Jane Doe"`
	SignatoryTitle  *string       `json:"signatory_title"   example:"Head of Education"`
	SignatoryEmail  *values.Email `json:"signatory_email"   example:"jane@trieoh.com"`
	SignatoryUserID *uuid.UUID    `json:"signatory_user_id"`
	// @ Storage object key or legacy absolute image URL.
	ImageURL values.Image `json:"image_url" validate:"required" example:"https://cdn.trieoh.com/signatures/jane.png"`
}

// @ Request body for signature request creation.
type CreateSignatureRequestInput struct {
	EditionID       uuid.UUID    `json:"-"`
	SignatoryName   string       `json:"signatory_name"    validate:"required,min=2,max=256" example:"Jane Doe"`
	SignatoryTitle  *string      `json:"signatory_title"   example:"Head of Education"`
	SignatoryEmail  values.Email `json:"signatory_email"   validate:"required"               example:"jane@example.com"`
	SignatoryUserID *uuid.UUID   `json:"signatory_user_id"`
	// @ Token lifetime in days. Defaults to 7 when omitted.
	ExpiresInDays *int `json:"expires_in_days" validate:"omitempty,min=1,max=365" example:"14"`
}

type SignatureRequestClaims struct {
	jwt.RegisteredClaims

	RequestID uuid.UUID `json:"request_id"`
	EditionID uuid.UUID `json:"edition_id"`
}

type SignatureRevocationClaims struct {
	jwt.RegisteredClaims

	SignatureID uuid.UUID `json:"signature_id"`
	EditionID   uuid.UUID `json:"edition_id"`
}
