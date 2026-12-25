package payssage

import (
	"context"
	"fmt"
	"uuid"
)

type CreateWalletRequest struct {
	Name           string     `json:"name"`
	OrganizationID *uuid.UUID `json:"organization_id,omitempty"`
}

func (c *Client) CreateWallet(ctx context.Context, req CreateWalletRequest) (*Wallet, error) {
	var out Wallet
	err := c.do(ctx, "POST", "/wallets", req, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetWallet(ctx context.Context, walletID uuid.UUID) (*Wallet, error) {
	var out Wallet
	err := c.do(ctx, "GET", fmt.Sprintf("/wallets/%s", walletID), nil, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) SetWalletFee(ctx context.Context, walletID uuid.UUID, feeBps int) error {
	return c.do(ctx, "PATCH", fmt.Sprintf("/wallets/%s/fee", walletID), map[string]int{"fee_bps": feeBps}, nil)
}

func (c *Client) ListWalletSellers(ctx context.Context, walletID uuid.UUID) ([]Seller, error) {
	var out list[Seller]
	err := c.do(ctx, "GET", fmt.Sprintf("/wallets/%s/sellers", walletID), nil, &out)
	if err != nil {
		return nil, err
	}
	return out.Items, nil
}
