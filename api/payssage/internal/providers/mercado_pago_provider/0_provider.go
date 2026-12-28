package mercado_pago_provider

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"payssage/gen/db"
	"payssage/gen/errs"
	"payssage/internal/apps"
	"payssage/internal/seal"
	"payssage/models"
	"uuid"

	"resty.dev/v3"
)

var _ apps.Provider = (*Provider)(nil)

// Settings are MercadoPago's addresses, and where a seller comes back to.
type Settings struct {
	APIURL      string
	AuthURL     string
	RedirectURL string
}

// Provider is one app on MercadoPago. It only sees the sellers and payments
// of that app.
type Provider struct {
	Settings

	app        models.ProviderApp
	db         *db.DB
	httpClient *resty.Client
	vault      *seal.Vault
}

func NewProvider(
	settings Settings,
	app models.ProviderApp,
	queries *db.DB,
	httpClient *resty.Client,
	vault *seal.Vault,
) *Provider {
	return &Provider{
		Settings:   settings,
		app:        app,
		db:         queries,
		httpClient: httpClient,
		vault:      vault,
	}
}

// CheckApp signs in as the app itself, which only works with the right ID and
// secret.
func (p *Provider) CheckApp(ctx context.Context) error {
	var mpErr map[string]any
	resp, err := p.httpClient.R().
		SetContext(ctx).
		SetBody(map[string]any{
			"grant_type": "client_credentials", "client_id": p.app.ClientID, "client_secret": p.app.ClientSecret,
		}).
		SetResultError(&mpErr).
		Post(p.APIURL + "/oauth/token")
	if err != nil {
		return fmt.Errorf("%w: mercadopago check app request: %w", errs.ErrProviderRequestFailed, err)
	}
	if resp.StatusCode() >= http.StatusInternalServerError {
		return mapMPError(ctx, "check app", resp.StatusCode(), resp.ResultError())
	}
	if resp.IsStatusFailure() {
		return errs.ErrCollectorCredentials
	}
	return nil
}

// Disconnect removes the app from the seller's account. MercadoPago takes a
// while to apply it, so the token can work for some time after.
func (p *Provider) Disconnect(ctx context.Context, seller *models.Seller) error {
	accessToken, err := p.sellerAccessToken(ctx, seller)
	if err != nil {
		return err
	}
	var mpErr map[string]any
	resp, err := p.httpClient.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+accessToken).
		SetResultError(&mpErr).
		Delete(p.APIURL + "/users/" + url.PathEscape(seller.ProviderUserID) + "/applications/" + url.PathEscape(p.app.ClientID))
	if err != nil {
		return fmt.Errorf("%w: mercadopago disconnect request: %w", errs.ErrProviderRequestFailed, err)
	}
	if resp.IsStatusFailure() {
		return mapMPError(ctx, "disconnect", resp.StatusCode(), resp.ResultError())
	}
	return nil
}

// seller is the one a payment goes to, as this app sees them.
func (p *Provider) seller(ctx context.Context, id uuid.UUID) (*models.Seller, error) {
	return p.db.GetSeller(ctx, db.GetSellerParams{ID: id, Sandbox: p.app.Sandbox, CollectorID: p.app.CollectorID})
}
