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
	Sandbox     bool       `json:"sandbox"`
	SellerID    *uuid.UUID `json:"seller_id"`
	CollectorID *uuid.UUID `json:"collector_id"`
	Reference   string     `json:"reference"` // the app's own label
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
}

type ProviderCredential struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	Provider    string
	Credentials ProviderCredentialData
	CreatedAt   time.Time
	RevokedAt   *time.Time
}

type ProviderCredentialData struct {
	AccessToken    string     `json:"access_token"`
	RefreshToken   string     `json:"refresh_token,omitempty"`
	ProviderUserID int        `json:"provider_user_id,omitempty"`
	PublicKey      string     `json:"public_key,omitempty"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
}

type ConnectInput struct {
	Provider         string
	Flow             OAuthFlow
	FinalRedirectURL string
	WalletID         *uuid.UUID
	SellerID         *uuid.UUID
	Reference        *string
}

type RevokeInput struct {
	Flow     OAuthFlow
	ID       uuid.UUID
	Provider string
}
