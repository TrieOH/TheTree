package mercado_pago_provider

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"time"

	"payssage/errs"
	"payssage/internal/sqlc"
	"payssage/models"

	"github.com/TrieOH/ts/kit/telemetry"
)

// tokenRefreshWindow is how long before expiry a seller's access token is
// renewed. MercadoPago tokens last 180 days, so a week leaves room for a
// failed refresh to be retried by later calls before the token dies.
const tokenRefreshWindow = 7 * 24 * time.Hour

// now is the clock the token checks read. A variable so tests can move it.
var now = time.Now

// sellerAccessToken returns the seller's MercadoPago access token, renewing
// it first through the refresh token when it is expired, close to expiring,
// or of unknown age (credentials saved before the expiry was tracked). It
// returns "" when the seller has no access token at all: each caller answers
// that its own way.
//
// Concurrent calls can race to refresh the same seller. Only the one whose
// refresh token is still stored saves its new pair (sellers.ReplaceCredentials);
// a loser, or a refresh MercadoPago rejects because the token was already
// rotated, re-reads the seller and uses what the winner saved.
//
// When the refresh fails and the token is known to be expired, the seller
// must connect again (SellerReconnectRequiredError). When it fails but the
// token may still be valid, the current token is used and the failure logged,
// so a MercadoPago hiccup never blocks a checkout that would have worked.
func (p *Provider) sellerAccessToken(ctx context.Context, seller *models.Seller) (string, error) {
	creds, err := p.openCreds(seller)
	if err != nil {
		return "", err
	}
	if creds.AccessToken == "" || !needsRefresh(creds) {
		return creds.AccessToken, nil
	}

	fresh, refreshErr := p.refreshToken(ctx, creds)
	if refreshErr == nil {
		saved, err := p.saveRefreshed(ctx, seller, creds, fresh)
		if err != nil {
			// The new pair is valid but was not stored: use it now. If
			// MercadoPago rotated the refresh token, the next refresh fails
			// and, once the old token expires, the seller reconnects.
			telemetry.Log().ErrorContext(ctx, "save refreshed mercadopago token",
				slog.String("seller_id", seller.ID.String()), telemetry.Err(err))
			return fresh.AccessToken, nil
		}
		return saved.AccessToken, nil
	}

	current, err := p.currentCreds(ctx, seller)
	if err == nil && current.RefreshToken != creds.RefreshToken && current.AccessToken != "" {
		return current.AccessToken, nil
	}

	if creds.ExpiresAt != nil && !now().Before(*creds.ExpiresAt) {
		telemetry.Log().ErrorContext(ctx, "mercadopago token expired and refresh failed",
			slog.String("seller_id", seller.ID.String()), telemetry.Err(refreshErr))
		return "", &errs.SellerReconnectRequiredError{SellerID: seller.ID}
	}
	telemetry.Log().WarnContext(ctx, "mercadopago token refresh failed; using the current token",
		slog.String("seller_id", seller.ID.String()), telemetry.Err(refreshErr))
	return creds.AccessToken, nil
}

func (p *Provider) openCreds(seller *models.Seller) (models.MercadoPagoCredentials, error) {
	var creds models.MercadoPagoCredentials
	err := p.vault.Open(seller.Credentials, &creds)
	if err != nil {
		return creds, fmt.Errorf("open seller credentials: %w", err)
	}
	return creds, nil
}

func needsRefresh(creds models.MercadoPagoCredentials) bool {
	if creds.RefreshToken == "" {
		return false
	}
	return creds.ExpiresAt == nil || creds.ExpiresAt.Sub(now()) < tokenRefreshWindow
}

// saveRefreshed stores the new pair if the stored refresh token is still the
// one this refresh started from; otherwise another call won the race, and
// its pair (re-read) is the one to use. The same token stored in other bytes
// was only encrypted in the meantime (sellers.seal), so the new pair
// still replaces it.
func (p *Provider) saveRefreshed(ctx context.Context, seller *models.Seller, old, fresh models.MercadoPagoCredentials) (models.MercadoPagoCredentials, error) {
	sealed, err := p.vault.Seal(fresh)
	if err != nil {
		return fresh, err
	}
	for stored := seller; ; {
		swapped, err := p.db.ReplaceSellerCredentials(ctx, sqlc.ReplaceSellerCredentialsParams{
			SellerID: seller.ID, Sandbox: p.app.Sandbox, CollectorID: p.app.CollectorID, OldCredentials: stored.Credentials, Credentials: sealed,
		})
		if err != nil || swapped == 1 {
			return fresh, err
		}
		stored, err = p.seller(ctx, seller.ID)
		if err != nil {
			return fresh, err
		}
		current, err := p.openCreds(stored)
		if err != nil || current.AccessToken == "" {
			return fresh, err
		}
		if current.RefreshToken != old.RefreshToken {
			return current, nil
		}
	}
}

func (p *Provider) currentCreds(ctx context.Context, seller *models.Seller) (models.MercadoPagoCredentials, error) {
	reread, err := p.seller(ctx, seller.ID)
	if err != nil {
		return models.MercadoPagoCredentials{}, err
	}
	return p.openCreds(reread)
}

// refreshToken trades the refresh token for a new pair at MercadoPago's
// OAuth endpoint. The seller's other fields carry over when the answer
// leaves them out.
func (p *Provider) refreshToken(ctx context.Context, creds models.MercadoPagoCredentials) (models.MercadoPagoCredentials, error) {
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
		SetBody(map[string]any{
			"grant_type":    "refresh_token",
			"client_id":     p.app.ClientID,
			"client_secret": p.app.ClientSecret,
			"refresh_token": creds.RefreshToken,
		}).
		SetResult(&result).
		SetResultError(&result).
		Post(p.APIURL + "/oauth/token")
	if err != nil {
		return creds, fmt.Errorf("%w: mercadopago token refresh request: %w", errs.ErrProviderRequestFailed, err)
	}
	if resp.IsStatusFailure() || result.AccessToken == "" {
		return creds, fmt.Errorf("mercadopago token refresh: status %d: %s", resp.StatusCode(), cmp.Or(result.Message, result.Error, "no access token"))
	}
	return models.MercadoPagoCredentials{
		PublicKey:      cmp.Or(result.PublicKey, creds.PublicKey),
		AccessToken:    result.AccessToken,
		RefreshToken:   cmp.Or(result.RefreshToken, creds.RefreshToken),
		ProviderUserID: cmp.Or(result.UserID, creds.ProviderUserID),
		ExpiresAt:      expiresAt(result.ExpiresIn),
	}, nil
}

// mpTokenTTL is MercadoPago's documented access-token lifetime, the
// fallback when an answer carries no expires_in.
const mpTokenTTL = 180 * 24 * time.Hour

// expiresAt turns MercadoPago's expires_in (seconds) into a time. Never nil
// for a fresh token: an unknown expiry would refresh on every call.
func expiresAt(expiresIn int64) *time.Time {
	ttl := time.Duration(expiresIn) * time.Second
	if expiresIn <= 0 {
		ttl = mpTokenTTL
	}
	t := new(now().Add(ttl))
	return t
}
