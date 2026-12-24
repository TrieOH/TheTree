package payments

import (
	"context"
	"fmt"
	payssage "sdk/payssage"
	"slices"
	"strings"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"
)

type PayssageClient interface {
	ConnectProvider(ctx context.Context, provider string, req payssage.ConnectProviderRequest) (string, error)
	ListWalletSellers(ctx context.Context, walletID uuid.UUID) ([]payssage.Seller, error)
}

type Deps struct {
	DB       *sqlc.DB
	Payssage PayssageClient
	Authz    *authz.Service
	WalletID uuid.UUID
	AppURL   string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// CompleteEventPayments persists the seller and provider public key on the event after the
// OAuth callback, verifying that the seller belongs to the platform wallet.
func (o *Operations) CompleteEventPayments(ctx context.Context, eventID, sellerID uuid.UUID, publicKey string) (*models.Event, error) {
	_, err := o.DB.GetEventByID(ctx, eventID)
	if err != nil {
		return nil, err
	}

	err = o.Authz.Event(ctx, eventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	sellers, err := o.Payssage.ListWalletSellers(ctx, o.WalletID)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(sellers, func(s payssage.Seller) bool { return s.ID == sellerID }) {
		return nil, errs.ErrSellerNotInPlatformWallet
	}

	return o.DB.SetEventPaymentsConfig(ctx, sqlc.SetEventPaymentsConfigParams{PayssageSellerID: &sellerID, PayssagePublicKey: &publicKey, ID: eventID})
}

// ConnectEventPayments starts the provider OAuth flow for a seller on the platform wallet.
// The callback URL embeds the event ID in the path so Payssage can append its
// query parameters unchanged.
func (o *Operations) ConnectEventPayments(ctx context.Context, eventID uuid.UUID, provider string) (*models.ConnectEventPaymentsResult, error) {
	_, err := o.DB.GetEventByID(ctx, eventID)
	if err != nil {
		return nil, err
	}

	err = o.Authz.Event(ctx, eventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	finalRedirectURL := fmt.Sprintf("%s/events/%s/payssage/oauth/callback",
		strings.TrimRight(o.AppURL, "/"), eventID)

	authURL, err := o.Payssage.ConnectProvider(ctx, provider, payssage.ConnectProviderRequest{
		Flow:             payssage.OAuthFlowSeller,
		WalletID:         &o.WalletID,
		FinalRedirectURL: finalRedirectURL,
	})
	if err != nil {
		return nil, err
	}

	return &models.ConnectEventPaymentsResult{AuthURL: authURL, WalletID: o.WalletID}, nil
}

// DisconnectEventPayments clears the seller and provider public key from the event without
// modifying the shared platform wallet.
func (o *Operations) DisconnectEventPayments(ctx context.Context, eventID uuid.UUID) error {
	_, err := o.DB.GetEventByID(ctx, eventID)
	if err != nil {
		return err
	}

	err = o.Authz.Event(ctx, eventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	_, err = o.DB.ClearEventPaymentsConfig(ctx, eventID)
	return err
}
