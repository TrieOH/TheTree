package models

import (
	"github.com/TrieOH/ts/kit/values"

	"time"
	"uuid"
)

type OAuthFlow string

const (
	OAuthFlowSeller OAuthFlow = "seller"
)

func (f OAuthFlow) IsValid() bool {
	switch f {
	case OAuthFlowSeller:
		return true
	default:
		return false
	}
}

func (f OAuthFlow) String() string {
	return string(f)
}

type OAuthState struct {
	State            string     `json:"state"`
	WalletID         *uuid.UUID `json:"wallet_id"`
	OrganizationID   *uuid.UUID `json:"organization_id"`
	OwnerID          uuid.UUID  `json:"owner_id"`
	Provider         string     `json:"provider"`
	Flow             OAuthFlow  `json:"flow"`
	FinalRedirectURL string     `json:"final_redirect_url"`
	// Sandbox is the side the connection is made on, and SellerID the seller
	// it's added to, nil for a new one.
	Sandbox         bool       `json:"sandbox"`
	SellerID        *uuid.UUID `json:"seller_id"`
	CollectorID     *uuid.UUID `json:"collector_id"`
	Reference       string     `json:"reference"`        // the app's own label
	ProviderAccount string     `json:"provider_account"` // the one made for a seller signing up
	CreatedAt       time.Time  `json:"created_at"`
	ExpiresAt       time.Time  `json:"expires_at"`
}

// @ Request body for starting a provider OAuth connection.
type ConnectInput struct {
	Provider string    `json:"-"`
	Flow     OAuthFlow `json:"flow" validate:"required" example:"seller"`
	// @ Where the user lands after the OAuth flow completes.
	FinalRedirectURL values.URL `json:"final_redirect_url" validate:"required"                            example:"https://app.trieoh.com/settings/payments"`
	WalletID         *uuid.UUID `json:"wallet_id"          example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	// @ A seller of the wallet to add this connection to. Use it to give
	// @ a seller its sandbox connection, or its real one: the seller
	// @ keeps its ID. The side is the one the wallet is on.
	SellerID *uuid.UUID `json:"seller_id"`
	// @ Your own label for this connection. It comes back in `seller.connected`.
	Reference *string         `json:"reference" validate:"omitempty,max=200"`
	Business  *SellerBusiness `json:"business"`
}

// @ Request body for revoking a provider connection.
type RevokeInput struct {
	Flow OAuthFlow `json:"flow" validate:"required" example:"seller"`
	// @ Seller ID.
	ID       uuid.UUID `json:"id" validate:"required" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	Provider string    `json:"-"`
}
