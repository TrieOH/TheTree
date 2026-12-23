package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type Product struct {
	ID                   uuid.UUID  `json:"id"`
	EditionID            uuid.UUID  `json:"edition_id"`
	VendorCode           string     `json:"vendor_code"`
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

type ProductVariant struct {
	ID          uuid.UUID       `json:"id"`
	EditionID   uuid.UUID       `json:"edition_id"`
	ProductID   uuid.UUID       `json:"product_id"`
	VendorCode  string          `json:"vendor_code"`
	Name        string          `json:"name"`
	Description *string         `json:"description"`
	Price       int64           `json:"price"`
	Stock       *int            `json:"stock"`
	GalleryURLs json.RawMessage `json:"gallery_urls"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   *time.Time      `json:"updated_at"`
	DeletedAt   *time.Time      `json:"deleted_at"`
}

type CreateInitialProductInput struct {
	EditionID            uuid.UUID `json:"edition_id"`
	VendorCode           string    `json:"vendor_code"`
	VariantVendorCode    string    `json:"variant_vendor_code"`
	RequiresRegistration bool      `json:"requires_registration"`
	Name                 string    `json:"name"`
	Description          *string   `json:"description"`
	Price                int64     `json:"price"`
	Stock                *int      `json:"stock"`
}

type CreateProductVariantInput struct {
	ProductID   uuid.UUID `json:"product_id"`
	VendorCode  string    `json:"vendor_code"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Price       int64     `json:"price"`
	Stock       *int      `json:"stock"`
}

type PatchProductInput struct {
	ProductID            uuid.UUID
	VendorCode           string
	RequiresRegistration bool
}

type PatchProductVariantInput struct {
	VariantID   uuid.UUID
	VendorCode  string
	Name        string
	Description PatchField[string]
	Price       int64
	Stock       PatchField[int]
	GalleryURLs *[]string // nil keeps them
}

type CreateInitialProductRequest struct {
	EditionID            uuid.UUID
	RequiresRegistration *bool
	VendorCode           string
	VariantVendorCode    string
	Name                 string
	Description          *string
	Price                int64
	Stock                *int
}

// StoreStockItem represents an item's stock; a nil Stock means unlimited.
type StoreStockItem struct {
	ID       uuid.UUID `json:"id"`
	ItemType string    `json:"item_type"`
	Stock    *int      `json:"stock"`
}
