package payments

import (
	"context"
	"fmt"
	payssage "sdk/payssage"
	"strings"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/cachetags"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/httpcache"
)

type PayssageClient interface {
	ConnectProvider(ctx context.Context, provider string, req payssage.ConnectProviderRequest) (string, error)
	ListWalletSellers(ctx context.Context, walletID uuid.UUID) ([]payssage.Seller, error)
}

type Deps struct {
	Events   ports.EventRepo
	Payssage PayssageClient
	Authz    *authz.Service
	WalletID uuid.UUID
	AppURL   string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

type ConnectResult struct {
	AuthURL  string    `json:"auth_url"`
	WalletID uuid.UUID `json:"wallet_id"`
}

// Complete persists the seller and provider public key on the event after the
// OAuth callback, verifying that the seller belongs to the platform wallet.
func (o *Operations) Complete(ctx context.Context, eventID, sellerID uuid.UUID, publicKey string) (*models.Event, error) {
	event, err := o.Events.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	sellers, err := o.Payssage.ListWalletSellers(ctx, o.WalletID)
	if err != nil {
		return nil, err
	}
	belongs := false
	for _, s := range sellers {
		if s.ID == sellerID {
			belongs = true
			break
		}
	}
	if !belongs {
		return nil, errs.ErrSellerNotInPlatformWallet
	}

	return o.Events.SetPaymentsConfig(ctx, event.ID, &sellerID, &publicKey)
}

// Connect starts the provider OAuth flow for a seller on the platform wallet.
// The callback URL embeds the event ID in the path so Payssage can append its
// query parameters unchanged.
func (o *Operations) Connect(ctx context.Context, eventID uuid.UUID, provider string) (*ConnectResult, error) {
	event, err := o.Events.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	finalRedirectURL := fmt.Sprintf("%s/events/%s/payssage/oauth/callback",
		strings.TrimRight(o.AppURL, "/"), event.ID)

	authURL, err := o.Payssage.ConnectProvider(ctx, provider, payssage.ConnectProviderRequest{
		Flow:             payssage.OAuthFlowSeller,
		WalletID:         &o.WalletID,
		FinalRedirectURL: finalRedirectURL,
	})
	if err != nil {
		return nil, err
	}

	return &ConnectResult{AuthURL: authURL, WalletID: o.WalletID}, nil
}

// Disconnect clears the seller and provider public key from the event without
// modifying the shared platform wallet.
func (o *Operations) Disconnect(ctx context.Context, eventID uuid.UUID) (*models.Event, error) {
	event, err := o.Events.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.Events.ClearPaymentsConfig(ctx, event.ID)
}

func (o *Operations) CompleteEventPayments(ctx context.Context, eventID, sellerID uuid.UUID, publicKey string) (*models.Event, error) {
	event, err := o.Complete(ctx, eventID, sellerID, publicKey)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Event(eventID), cachetags.Events)
	return event, nil
}

func (o *Operations) ConnectEventPayments(ctx context.Context, eventID uuid.UUID, provider string) (*models.ConnectEventPaymentsResult, error) {
	res, err := o.Connect(ctx, eventID, provider)
	if err != nil {
		return nil, err
	}
	return &models.ConnectEventPaymentsResult{
		AuthURL:  res.AuthURL,
		WalletID: res.WalletID,
	}, nil
}

func (o *Operations) DisconnectEventPayments(ctx context.Context, eventID uuid.UUID) error {
	_, err := o.Disconnect(ctx, eventID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.Event(eventID), cachetags.Events)
	return nil
}
