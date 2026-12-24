package payssage

import (
	"context"
	"fmt"
	"net/url"
	"uuid"
)

type OAuthFlow string

const (
	OAuthFlowCollector OAuthFlow = "collector"
	OAuthFlowSeller    OAuthFlow = "seller"
)

type ConnectProviderRequest struct {
	Flow           OAuthFlow  `json:"flow"`
	WalletID       *uuid.UUID `json:"wallet_id,omitempty"`
	OrganizationID *uuid.UUID `json:"organization_id,omitempty"`
	// SellerID adds the connection to a seller the wallet already has, like
	// its sandbox one. Reference is your own label, given back in
	// seller.connected.
	SellerID         *uuid.UUID `json:"seller_id,omitempty"`
	Reference        string     `json:"reference,omitempty"`
	FinalRedirectURL string     `json:"final_redirect_url"`
}

type ConnectProviderPayload struct {
	Flow           OAuthFlow  `json:"flow"`
	WalletID       *uuid.UUID `json:"wallet_id,omitempty"`
	OrganizationID *uuid.UUID `json:"organization_id,omitempty"`
	// SellerID adds the connection to a seller the wallet already has, like
	// its sandbox one. Reference is your own label, given back in
	// seller.connected.
	SellerID         *uuid.UUID `json:"seller_id,omitempty"`
	Reference        string     `json:"reference,omitempty"`
	FinalRedirectURL string     `json:"final_redirect_url"`
}

// ConnectProvider starts a provider OAuth flow (collector or seller) and
// returns the provider consent URL. Payssage handles the provider callback
// (/providers/{provider}/callback) and redirects to FinalRedirectURL.
func (c *Client) ConnectProvider(ctx context.Context, provider string, req ConnectProviderRequest) (string, error) {
	switch provider {
	case "", ".", "..":
		return "", fmt.Errorf("payssage: invalid provider %q", provider)
	}
	var out string
	err := c.do(ctx, "POST", fmt.Sprintf("/providers/%s/connect", url.PathEscape(provider)), ConnectProviderPayload(req), &out)
	if err != nil {
		return "", err
	}
	return out, nil
}
