package models

import (
	"time"
	"uuid"
)

type OAuthFlow string

const (
	OAuthFlowCollector OAuthFlow = "collector"
	OAuthFlowSeller    OAuthFlow = "seller"
)

func (f OAuthFlow) IsValid() bool {
	switch f {
	case OAuthFlowCollector, OAuthFlowSeller:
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

type ConnectInput struct {
	Provider         string
	Flow             OAuthFlow
	FinalRedirectURL string
	WalletID         *uuid.UUID
	SellerID         *uuid.UUID
	Reference        *string
	Business         *SellerBusiness
}

type RevokeInput struct {
	Flow     OAuthFlow
	ID       uuid.UUID
	Provider string
}
