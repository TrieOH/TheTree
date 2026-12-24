package oauth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"payssage/errs"
	"payssage/internal/authz"
	"payssage/internal/providers"
	"payssage/internal/seal"
	"payssage/models"
	"payssage/ports"
	"strconv"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Deps struct {
	Wallets    ports.WalletRepo
	Orgs       ports.OrganizationRepo
	OAuth      ports.OAuthStateRepo
	Collectors ports.CollectorRepo
	Sellers    ports.SellerRepo
	Authz      *authz.Service
	Registry   providers.PaymentProviders
	Vault      *seal.Vault
	Tx         database.TxRunner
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

	kind, err := providers.FromString(ctx, provider)
	if err != nil {
		return "", err
	}

	oauthProvider := o.Registry.OAuth[providers.Side{Name: kind, Sandbox: oauthState.Sandbox}]
	credentialData, err := oauthProvider.ExchangeCode(ctx, code)
	if err != nil {
		return "", err
	}

	sealed, err := o.Vault.Seal(credentialData)
	if err != nil {
		return "", err
	}

	var credentialID string
	switch oauthState.Flow {
	case models.OAuthFlowCollector:
		collector, err := o.Collectors.Create(ctx, models.Collector{
			OwnerID:        oauthState.OwnerID,
			OrganizationID: oauthState.OrganizationID,
			Provider:       provider,
			ProviderUserID: strconv.Itoa(credentialData.ProviderUserID),
			Credentials:    sealed,
		})
		if err != nil {
			return "", err
		}
		credentialID = collector.ID.String()
	case models.OAuthFlowSeller:
		if oauthState.WalletID == nil {
			return "", errs.ErrSellerFlowNeedsWallet
		}
		connection := models.Seller{
			WalletID:       *oauthState.WalletID,
			Provider:       provider,
			Sandbox:        oauthState.Sandbox,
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
		credentialID = seller.ID.String()
	default:
		return "", errs.ErrInvalidFlow
	}

	return fmt.Sprintf("%s?credential_id=%s&public_key=%s", oauthState.FinalRedirectURL, credentialID, credentialData.PublicKey), nil
}

func (o *Operations) ConnectProvider(ctx context.Context, payload models.ConnectInput) (string, error) {
	var ownerID uuid.UUID
	var walletID, organizationID *uuid.UUID
	var onSandbox bool // a seller connects on the side its wallet is on

	switch payload.Flow {
	case models.OAuthFlowSeller:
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
		if payload.SellerID != nil {
			seller, err := o.Sellers.GetByID(ctx, *payload.SellerID, wallet.Sandbox)
			if err != nil {
				return "", err
			}
			if seller.WalletID != wallet.ID {
				return "", errs.ErrSellerNotFound
			}
		}
		ownerID, walletID, onSandbox = wallet.OwnerID, &wallet.ID, wallet.Sandbox

	case models.OAuthFlowCollector:
		ident, err := o.Authz.Person(ctx)
		if err != nil {
			return "", err
		}
		ownerID = ident.Sub.ID
		if payload.OrganizationID != nil {
			org, err := o.Orgs.GetByID(ctx, *payload.OrganizationID)
			if err != nil {
				return "", err
			}
			_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleAdmin)
			if err != nil {
				return "", err
			}
			organizationID = payload.OrganizationID
		}

	default:
		return "", errs.ErrInvalidFlow
	}

	provider, err := providers.FromString(ctx, payload.Provider)
	if err != nil {
		return "", err
	}

	stateToken, err := generateState()
	if err != nil {
		return "", err
	}

	_, err = o.OAuth.Create(ctx, models.OAuthState{
		State:            stateToken,
		WalletID:         walletID,
		OrganizationID:   organizationID,
		OwnerID:          ownerID,
		Provider:         provider.String(),
		Flow:             payload.Flow,
		FinalRedirectURL: payload.FinalRedirectURL,
		Sandbox:          onSandbox,
		SellerID:         payload.SellerID,
		ExpiresAt:        time.Now().Add(5 * time.Minute),
	})
	if err != nil {
		return "", err
	}

	return o.Registry.OAuth[providers.Side{Name: provider, Sandbox: onSandbox}].BuildAuthURL(stateToken), nil
}

func generateState() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (o *Operations) RevokeProvider(ctx context.Context, input models.RevokeInput) error {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return err
	}

	switch input.Flow {
	case models.OAuthFlowCollector:
		var collector *models.Collector
		collector, err = o.Collectors.GetByID(ctx, input.ID)
		if err != nil {
			return err
		}
		if collector.Provider != input.Provider {
			return errs.ErrProviderMismatch
		}
		if collector.OrganizationID != nil {
			var org *models.Organization
			org, err = o.Orgs.GetByID(ctx, *collector.OrganizationID)
			if err != nil {
				return err
			}
			_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleAdmin)
			if err != nil {
				return err
			}
		} else if collector.OwnerID != ident.Sub.ID {
			return errs.ErrNotResourceOwner
		}
		return o.Collectors.Revoke(ctx, input.ID)

	case models.OAuthFlowSeller:
		var seller *models.Seller
		seller, err = o.Sellers.GetByID(ctx, input.ID, false)
		if err != nil {
			return err
		}
		if seller.Provider != input.Provider {
			return errs.ErrProviderMismatch
		}
		var wallet *models.Wallet
		wallet, err = o.Wallets.GetByID(ctx, seller.WalletID)
		if err != nil {
			return err
		}
		if wallet.OrganizationID != nil {
			var org *models.Organization
			org, err = o.Orgs.GetByID(ctx, *wallet.OrganizationID)
			if err != nil {
				return err
			}
			_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleAdmin)
			if err != nil {
				return err
			}
		} else if wallet.OwnerID != ident.Sub.ID {
			return errs.ErrNotResourceOwner
		}
		return o.Sellers.Revoke(ctx, input.ID, wallet.Sandbox)

	default:
		return errs.ErrInvalidFlow
	}
}
