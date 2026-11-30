package mercado_pago_provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
	"uuid"

	"payssage/errs"
	"payssage/internal/config"
	"payssage/models"

	"resty.dev/v3"
)

// mpRouter answers the OAuth token endpoint and the payments endpoint
// separately and records the bearer token each payment was sent with.
type mpRouter struct {
	tokenStatus   int
	tokenBody     string
	tokenCalls    int
	paymentBearer []string
}

func (m *mpRouter) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := http.StatusCreated, mpApproved
	if r.URL.Path == "/oauth/token" {
		m.tokenCalls++
		status, body = m.tokenStatus, m.tokenBody
	} else {
		m.paymentBearer = append(m.paymentBearer, r.Header.Get("Authorization"))
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewBufferString(body)),
		Request:    r,
	}, nil
}

// credSellers is a seller repo whose credentials can be replaced, with an
// optional rival write that lands first (a concurrent refresh).
type credSellers struct {
	fakeSellers
	rival []byte
	saved []byte
}

func (c *credSellers) ReplaceCredentials(_ context.Context, _ uuid.UUID, oldRefresh string, creds []byte) (bool, error) {
	if c.rival != nil {
		c.seller = &models.Seller{ID: c.seller.ID, WalletID: c.seller.WalletID, Provider: c.seller.Provider, Credentials: c.rival}
		return false, nil
	}
	stored, _ := parseCreds(c.seller.Credentials)
	if stored.RefreshToken != oldRefresh {
		return false, nil
	}
	c.saved = creds
	c.seller = &models.Seller{ID: c.seller.ID, WalletID: c.seller.WalletID, Provider: c.seller.Provider, Credentials: creds}
	return true, nil
}

var fixedNow = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

func frozenClock(t *testing.T) {
	t.Helper()
	old := now
	now = func() time.Time { return fixedNow }
	t.Cleanup(func() { now = old })
}

func sellerWith(walletID uuid.UUID, expires *time.Time) *models.Seller {
	//nolint:gosec // test fixture, not a real credential
	creds, _ := json.Marshal(models.MercadoPagoCredentials{
		PublicKey: "PK", AccessToken: "OLD_AT", RefreshToken: "OLD_RT", ProviderUserID: 7, ExpiresAt: expires,
	})
	return &models.Seller{ID: uuid.New(), WalletID: walletID, Provider: "mercadopago", Credentials: creds}
}

func refreshProvider(sellers *credSellers, wallet *models.Wallet, rt *mpRouter) *Provider {
	return &Provider{
		cfg:        config.MercadoPagoConfig{MpAccessToken: "TEST", MpClientID: "cid", MpClientSecret: "csecret"},
		intents:    fakeIntents{},
		collectors: fakeCollectors{},
		sellers:    sellers,
		wallets:    &fakeWallets{wallet: wallet},
		httpClient: resty.New().SetTransport(rt),
	}
}

func at(d time.Duration) *time.Time { t := fixedNow.Add(d); return &t }

const refreshed = `{"access_token":"NEW_AT","refresh_token":"NEW_RT","expires_in":15552000,"user_id":7}`

func checkoutWith(t *testing.T, p *Provider, seller *models.Seller) error {
	t.Helper()
	return p.Checkout(context.Background(), testIntent(seller.WalletID, seller.ID), json.RawMessage(cardCheckoutData))
}

func TestSellerToken_RefreshesNearExpiryAndSaves(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	sellers := &credSellers{fakeSellers: fakeSellers{seller: sellerWith(wallet.ID, at(2*24*time.Hour))}}
	rt := &mpRouter{tokenStatus: http.StatusOK, tokenBody: refreshed}

	err := checkoutWith(t, refreshProvider(sellers, wallet, rt), sellers.seller)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if len(rt.paymentBearer) != 1 || rt.paymentBearer[0] != "Bearer NEW_AT" {
		t.Fatalf("the payment must use the refreshed token, got %v", rt.paymentBearer)
	}
	saved, _ := parseCreds(sellers.saved)
	if saved.RefreshToken != "NEW_RT" || saved.PublicKey != "PK" || saved.ExpiresAt == nil || !saved.ExpiresAt.Equal(fixedNow.Add(180*24*time.Hour)) {
		t.Fatalf("want the new pair saved with its expiry and the public key kept, got %+v", saved)
	}
}

func TestSellerToken_FreshTokenIsUsedAsIs(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	sellers := &credSellers{fakeSellers: fakeSellers{seller: sellerWith(wallet.ID, at(90*24*time.Hour))}}
	rt := &mpRouter{}

	err := checkoutWith(t, refreshProvider(sellers, wallet, rt), sellers.seller)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if rt.tokenCalls != 0 || rt.paymentBearer[0] != "Bearer OLD_AT" {
		t.Fatalf("a token far from expiry must not be refreshed, got %d refreshes, %v", rt.tokenCalls, rt.paymentBearer)
	}
}

func TestSellerToken_UnknownExpiryIsRefreshedOnce(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	sellers := &credSellers{fakeSellers: fakeSellers{seller: sellerWith(wallet.ID, nil)}}
	rt := &mpRouter{tokenStatus: http.StatusOK, tokenBody: refreshed}
	p := refreshProvider(sellers, wallet, rt)

	for range 2 {
		err := checkoutWith(t, p, sellers.seller)
		if err != nil {
			t.Fatalf("Checkout: %v", err)
		}
	}
	if rt.tokenCalls != 1 {
		t.Fatalf("credentials without an expiry must be refreshed once, then tracked; got %d refreshes", rt.tokenCalls)
	}
}

func TestSellerToken_ExpiredAndRefreshFailsAsksToReconnect(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	sellers := &credSellers{fakeSellers: fakeSellers{seller: sellerWith(wallet.ID, at(-time.Hour))}}
	rt := &mpRouter{tokenStatus: http.StatusBadRequest, tokenBody: `{"error":"invalid_grant","message":"invalid refresh_token"}`}

	err := checkoutWith(t, refreshProvider(sellers, wallet, rt), sellers.seller)
	var reconnect *errs.SellerReconnectRequiredError
	if !errors.As(err, &reconnect) || reconnect.SellerID != sellers.seller.ID {
		t.Fatalf("want SellerReconnectRequiredError for the seller, got %v", err)
	}
	if len(rt.paymentBearer) != 0 {
		t.Fatal("no payment may be attempted with an expired token")
	}
}

func TestSellerToken_StillValidAndRefreshFailsUsesCurrentToken(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	sellers := &credSellers{fakeSellers: fakeSellers{seller: sellerWith(wallet.ID, at(24*time.Hour))}}
	rt := &mpRouter{tokenStatus: http.StatusInternalServerError, tokenBody: `{"message":"boom"}`}

	err := checkoutWith(t, refreshProvider(sellers, wallet, rt), sellers.seller)
	if err != nil {
		t.Fatalf("a failed refresh must not block a still-valid token: %v", err)
	}
	if rt.paymentBearer[0] != "Bearer OLD_AT" {
		t.Fatalf("want the current token, got %v", rt.paymentBearer)
	}
}

func TestSellerToken_LosingTheRaceUsesTheWinnersToken(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	//nolint:gosec // test fixture, not a real credential
	rival, _ := json.Marshal(models.MercadoPagoCredentials{AccessToken: "RIVAL_AT", RefreshToken: "RIVAL_RT", ExpiresAt: at(180 * 24 * time.Hour)})
	sellers := &credSellers{fakeSellers: fakeSellers{seller: sellerWith(wallet.ID, at(time.Hour))}, rival: rival}
	rt := &mpRouter{tokenStatus: http.StatusOK, tokenBody: refreshed}

	err := checkoutWith(t, refreshProvider(sellers, wallet, rt), sellers.seller)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if rt.paymentBearer[0] != "Bearer RIVAL_AT" {
		t.Fatalf("the loser of a refresh race must use the stored winner's token, got %v", rt.paymentBearer)
	}
}

func TestExpiresAt_FallsBackToTheTokenLifetime(t *testing.T) {
	frozenClock(t)
	if got := expiresAt(0); got == nil || !got.Equal(fixedNow.Add(mpTokenTTL)) {
		t.Fatalf("want now+180d without expires_in, got %v", got)
	}
	if got := expiresAt(3600); !got.Equal(fixedNow.Add(time.Hour)) {
		t.Fatalf("want now+1h, got %v", got)
	}
}
