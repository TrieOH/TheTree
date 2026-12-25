package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
)

// @ A purchasable ticket type. `price_cents` is integer cents.
type TicketType struct {
	ID          uuid.UUID `json:"id"`
	EditionID   uuid.UUID `json:"edition_id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	// @ Minimum access level the ticket grants (gates areas/programs).
	AccessLevel int `json:"access_level"`
	// @ Price in integer cents.
	PriceCents int64 `db:"price" json:"price_cents"`
	// @ Maximum number of tickets for sale; null = unlimited.
	MaxQuantity *int       `json:"max_quantity"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at"`
}

// @ Request body for ticket type creation.
type CreateTicketTypeInput struct {
	EditionID   uuid.UUID `json:"-"`
	Name        string    `json:"name"         validate:"required,min=2"`
	Description *string   `json:"description"`
	AccessLevel int       `json:"access_level" validate:"min=0"`
	PriceCents  int64     `json:"price_cents"  validate:"min=0"`
	// @ Null = unlimited.
	MaxQuantity *int `json:"max_quantity"`
}

// @ Request body for ticket type updates.
type PatchTicketTypeInput struct {
	TicketTypeID uuid.UUID           `json:"-"`
	Name         string              `json:"name"         validate:"required,min=2"`
	Description  patch.Field[string] `json:"description"`
	AccessLevel  int                 `json:"access_level" validate:"min=0"`
	PriceCents   int64               `json:"price_cents"  validate:"min=0"`
	MaxQuantity  patch.Field[int]    `json:"max_quantity"`
}
