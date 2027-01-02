package models

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
	"github.com/TrieOH/ts/kit/types"
)

// @ A purchasable product for an edition.
type Product struct {
	ID        uuid.UUID `json:"id"`
	EditionID uuid.UUID `json:"edition_id"`
	// @ Caller-defined unique product code within the edition.
	VendorCode string `json:"vendor_code"`
	// @ Whether buying this product requires an event registration.
	RequiresRegistration bool       `json:"requires_registration"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            *time.Time `json:"updated_at"`
	DeletedAt            *time.Time `json:"deleted_at"`
}

type ProductPurchaseStatus string

const (
	ProductPurchaseStatusPending   ProductPurchaseStatus = "pending"
	ProductPurchaseStatusConfirmed ProductPurchaseStatus = "confirmed"
	ProductPurchaseStatusCancelled ProductPurchaseStatus = "cancelled"
	ProductPurchaseStatusExpired   ProductPurchaseStatus = "expired"
)

// ProductPurchase is one buyer's purchase of a product variant at an edition.
// Created pending at checkout; flipped confirmed/cancelled/expired by the
// webhook receiver and expiry worker.
type ProductPurchase struct {
	ID               uuid.UUID             `json:"id"`
	EditionID        uuid.UUID             `json:"edition_id"`
	VariantID        uuid.UUID             `json:"variant_id"`
	PurchaserID      uuid.UUID             `json:"purchaser_id"`
	RecipientID      *uuid.UUID            `json:"recipient_id"`
	RegistrationID   *uuid.UUID            `json:"registration_id"`
	Quantity         int                   `json:"quantity"`
	Status           ProductPurchaseStatus `json:"status"`
	StatusReason     *string               `json:"status_reason"`
	PayssageIntentID *uuid.UUID            `json:"payssage_intent_id"`
	CreatedAt        time.Time             `json:"created_at"`
	UpdatedAt        *time.Time            `json:"updated_at"`
	DeletedAt        *time.Time            `json:"deleted_at"`
}

// @ A variant (size/color/... ) of a product. `price` is integer cents.
type ProductVariant struct {
	ID          uuid.UUID `json:"id"`
	EditionID   uuid.UUID `json:"edition_id"`
	ProductID   uuid.UUID `json:"product_id"`
	VendorCode  string    `json:"vendor_code"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	// @ Price in integer cents.
	Price int64 `json:"price"`
	// @ Remaining stock; null = unlimited.
	Stock *int `json:"stock"`
	// @ Gallery image URLs (JSON array).
	// @type []string
	GalleryURLs json.RawMessage `json:"gallery_urls"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   *time.Time      `json:"updated_at"`
	DeletedAt   *time.Time      `json:"deleted_at"`
}

// @ Request body for creating a product with its first variant.
type CreateInitialProductInput struct {
	EditionID            uuid.UUID  `json:"-"`
	VendorCode           VendorCode `json:"vendor_code"           validate:"required"       example:"TEE-2026"`
	VariantVendorCode    VendorCode `json:"variant_vendor_code"   validate:"required"       example:"TEE-2026-BLACK-M"`
	RequiresRegistration *bool      `json:"requires_registration" example:"false"`
	Name                 string     `json:"name"                  validate:"required,min=2" example:"Conference T-Shirt"`
	Description          *string    `json:"description"           example:"Black, size M."`
	// @ Price in integer cents.
	Price Cents `json:"price" example:"8900"`
	Stock *int  `json:"stock" validate:"omitempty,min=0" example:"100"`
}

// @ Request body for variant creation.
type CreateProductVariantInput struct {
	ProductID   uuid.UUID  `json:"-"`
	VendorCode  VendorCode `json:"vendor_code" validate:"required"        example:"TEE-2026-WHITE-L"`
	Name        string     `json:"name"        validate:"required,min=2"  example:"Conference T-Shirt (White, L)"`
	Description *string    `json:"description" example:"White, size L."`
	Price       Cents      `json:"price"       example:"8900"`
	Stock       *int       `json:"stock"       validate:"omitempty,min=0" example:"50"`
}

// @ Request body for product updates.
type PatchProductInput struct {
	ProductID            uuid.UUID   `json:"-"`
	VendorCode           *VendorCode `json:"vendor_code,omitempty"`
	RequiresRegistration *bool       `json:"requires_registration,omitempty"`
}

// @ Request body for variant updates.
type PatchProductVariantInput struct {
	VariantID   uuid.UUID           `json:"-"`
	VendorCode  *VendorCode         `json:"vendor_code,omitempty"`
	Name        *string             `json:"name,omitempty"        validate:"omitempty,min=2"`
	Description patch.Field[string] `json:"description,omitzero"`
	Price       *Cents              `json:"price,omitempty"`
	Stock       patch.Field[int]    `json:"stock,omitzero"        validate:"omitempty,min=0"`
	GalleryURLs *[]types.Image      `json:"gallery_urls"` // nil keeps them
}

// StoreStockItem represents an item's stock; a nil Stock means unlimited.
// @ One purchasable item's stock position — the REST twin of the SSE
// @ `snapshot`/`stock` payload. `stock` null = unlimited.
type StoreStockItem struct {
	ID uuid.UUID `json:"id"`
	// @ What kind of item a storefront stock position refers to. Program
	// @ occurrences have a capacity, filled by the free sign-up.
	ItemType string `json:"item_type" validate:"oneof=ticket product program_occurrence"`
	// @ Available units (base − reserved); null = unlimited.
	Stock *int `json:"stock"`
}
