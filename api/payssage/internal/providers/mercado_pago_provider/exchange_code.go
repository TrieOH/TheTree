package mercado_pago_provider

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"payssage/models"
	"strconv"

	"github.com/TrieOH/ts/kit/telemetry"
)

func (p *Provider) tokenRequestBody(code string) map[string]any {
	return map[string]any{
		"grant_type":    "authorization_code",
		"client_id":     p.app.ClientID,
		"client_secret": p.app.ClientSecret,
		"code":          code,
		"redirect_uri":  p.RedirectURL,
	}
}

// StartConnect needs nothing from MercadoPago first: the seller already has an
// account there, and only approves.
func (p *Provider) StartConnect(_ context.Context, start models.ConnectStart) (string, *models.ProviderAccount, error) {
	return p.authURL(start.State), nil, nil
}

// FinishConnect trades the code for the seller's tokens.
func (p *Provider) FinishConnect(ctx context.Context, code, _ string) (*models.ProviderAccount, error) {
	var result struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		PublicKey    string `json:"public_key"`
		UserID       int    `json:"user_id"`
		ExpiresIn    int64  `json:"expires_in"`
		Error        string `json:"error"`
		Message      string `json:"message"`
	}

	resp, err := p.httpClient.R().
		SetContext(ctx).
		SetBody(p.tokenRequestBody(code)).
		SetResult(&result).
		SetResultError(&result).
		Post(p.APIURL + "/oauth/token")
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "error executing MP exchange code request", telemetry.Err(err))
		return nil, err
	}

	if result.AccessToken == "" {
		telemetry.Log().ErrorContext(ctx, "MP exchange code response had empty access token",
			slog.Int("status", resp.StatusCode()),
			slog.String("mp_error", result.Error),
			slog.String("mp_message", result.Message),
		)
		return nil, fmt.Errorf("MP token exchange failed: status %d: %s", resp.StatusCode(), cmp.Or(result.Message, result.Error, "no access token"))
	}

	return &models.ProviderAccount{
		ID: strconv.Itoa(result.UserID), Ready: true, PublicKey: result.PublicKey, Methods: p.Capabilities().Methods,
		Credentials: models.MercadoPagoCredentials{
			AccessToken: result.AccessToken, RefreshToken: result.RefreshToken, ProviderUserID: result.UserID,
			PublicKey: result.PublicKey, ExpiresAt: expiresAt(result.ExpiresIn),
		},
	}, nil
}

func (*Provider) Capabilities() models.ProviderCapabilities {
	return models.ProviderCapabilities{
		Provider: "mercadopago", Methods: []models.PaymentMethod{models.PaymentMethodPix, models.PaymentMethodCard},
		Installments: true, PartialRefunds: true,
	}
}
