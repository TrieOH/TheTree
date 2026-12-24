package oauth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"payssage/errs"
	"payssage/internal/apps"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/seal"
	"payssage/models"
	"payssage/ports"
	"strconv"
	"time"

	"github.com/TrieOH/ts/kit/database"
)

type Deps struct {
	Wallets ports.WalletRepo
	OAuth   ports.OAuthStateRepo
	Sellers ports.SellerRepo
	Authz   *authz.Service
	Apps    *apps.Apps
	Vault   *seal.Vault
	Tx      database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ProviderCallback(ctx context.Context, provider, code, state string) (string, error) {
	oauthState, err := o.OAuth.Get(ctx, state)
	if err != nil {
		return "", err
	}
	if oauthState.Provider != provider {
		return "", errs.ErrInvalidProvider
	}
	if oauthState.WalletID == nil {
		return "", errs.ErrSellerFlowNeedsWallet
	}

	app, err := o.Apps.ByKey(ctx, models.AppKey{Sandbox: oauthState.Sandbox, CollectorID: oauthState.CollectorID})
	if err != nil {
		return "", err
	}
	oauthProvider, err := o.Apps.Provider(app)
	if err != nil {
		return "", err
	}
	credentialData, err := oauthProvider.ExchangeCode(ctx, code)
	if err != nil {
		return "", err
	}
	sealed, err := o.Vault.Seal(credentialData)
	if err != nil {
		return "", err
	}

	connection := models.Seller{
		WalletID:       *oauthState.WalletID,
		Provider:       provider,
		Sandbox:        app.Sandbox,
		CollectorID:    app.CollectorID,
		ProviderUserID: strconv.Itoa(credentialData.ProviderUserID),
		Credentials:    sealed,
	}
	if oauthState.SellerID != nil {
		connection.ID = *oauthState.SellerID
	}
	var seller *models.Seller
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		seller, err = o.Sellers.Connect(ctx, connection)
		return err
	})
	if err != nil {
		return "", err
	}
	audit.Log(ctx, "seller.connect", slog.String("wallet_id", seller.WalletID.String()), slog.String("seller_id", seller.ID.String()))

	return fmt.Sprintf("%s?credential_id=%s&public_key=%s", oauthState.FinalRedirectURL, seller.ID, credentialData.PublicKey), nil
}

// ConnectProvider starts a seller's connection to the app its wallet uses, on
// the side the wallet is on.
func (o *Operations) ConnectProvider(ctx context.Context, payload models.ConnectInput) (string, error) {
	if payload.Flow != models.OAuthFlowSeller {
		return "", errs.ErrInvalidFlow
	}
	if payload.WalletID == nil {
		return "", errs.ErrSellerFlowNeedsWallet
	}
	wallet, err := o.Wallets.GetByID(ctx, *payload.WalletID)
	if err != nil {
		return "", err
	}
	err = o.Authz.Payments(ctx, wallet.ID, models.OrganizationRoleAdmin)
	if err != nil {
		return "", err
	}
	app, _, err := o.Apps.ForWallet(ctx, wallet)
	if err != nil {
		return "", err
	}
	if app.Provider != payload.Provider {
		return "", errs.ErrProviderMismatch
	}
	if payload.SellerID != nil {
		seller, err := o.Sellers.GetByID(ctx, *payload.SellerID, app.AppKey)
		if err != nil {
			return "", err
		}
		if seller.WalletID != wallet.ID || seller.Provider != app.Provider {
			return "", errs.ErrSellerNotFound
		}
	}

	provider, err := o.Apps.Provider(app)
	if err != nil {
		return "", err
	}
	stateToken, err := generateState()
	if err != nil {
		return "", err
	}
	_, err = o.OAuth.Create(ctx, models.OAuthState{
		State:            stateToken,
		WalletID:         &wallet.ID,
		OwnerID:          wallet.OwnerID,
		Provider:         app.Provider,
		Flow:             payload.Flow,
		FinalRedirectURL: payload.FinalRedirectURL,
		Sandbox:          app.Sandbox,
		CollectorID:      app.CollectorID,
		SellerID:         payload.SellerID,
		ExpiresAt:        time.Now().Add(5 * time.Minute),
	})
	if err != nil {
		return "", err
	}
	return provider.BuildAuthURL(stateToken), nil
}

func generateState() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// RevokeProvider disconnects a seller from the app its wallet uses now.
func (o *Operations) RevokeProvider(ctx context.Context, input models.RevokeInput) error {
	if input.Flow != models.OAuthFlowSeller {
		return errs.ErrInvalidFlow
	}
	seller, err := o.Sellers.GetByID(ctx, input.ID, models.AppKey{})
	if err != nil {
		return err
	}
	_, err = o.Authz.Wallet(ctx, seller.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}
	if seller.Provider != input.Provider {
		return errs.ErrProviderMismatch
	}
	wallet, err := o.Wallets.GetByID(ctx, seller.WalletID)
	if err != nil {
		return err
	}
	app, _, err := o.Apps.ForWallet(ctx, wallet)
	if err != nil {
		return err
	}
	err = o.Sellers.Revoke(ctx, input.ID, app.AppKey)
	if err != nil {
		return err
	}
	audit.Log(ctx, "seller.disconnect", slog.String("wallet_id", seller.WalletID.String()), slog.String("seller_id", seller.ID.String()))
	return nil
}
