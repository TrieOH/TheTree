package mercado_pago_provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"payssage/errs"
	"payssage/internal/seal"
	"payssage/models"
	"payssage/ports"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// credSellers is a seller repo whose GetByID answers with reads in turn
// (the last repeating) and whose ReplaceCredentials, from what the
// first read holds, reports swapped. It returns the captor of the credentials saved.
func credSellers(t *testing.T, swapped bool, reads ...*models.Seller) (ports.SellerRepo, matchers.ArgumentCaptor[json.RawMessage]) {
	t.Helper()
	sellers := mock.Mock[ports.SellerRepo](mock.NewMockController(t))
	answers := mock.When(sellers.GetByID(mock.AnyContext(), mock.Equal(reads[0].ID), mock.Any[models.AppKey]()))
	for _, seller := range reads {
		answers = answers.ThenReturn(seller, nil)
	}
	saved := mock.Captor[json.RawMessage]()
	_ = mock.When(sellers.ReplaceCredentials(mock.AnyContext(), mock.Equal(reads[0].ID), mock.Any[models.AppKey](), mock.Equal(reads[0].Credentials), saved.Capture())).
		ThenReturn(swapped, nil)
	return sellers, saved
}

// withCreds is seller holding creds instead.
func withCreds(seller *models.Seller, creds models.MercadoPagoCredentials) *models.Seller {
	raw, _ := json.Marshal(creds) //nolint:gosec // test fixture, not a real credential
	return &models.Seller{ID: seller.ID, WalletID: seller.WalletID, Provider: seller.Provider, Credentials: raw}
}

// bearers are the Authorization headers the payments were sent with.
func bearers(mp *mpServer) []string {
	reqs := mp.to("/v1/payments")
	out := make([]string, 0, len(reqs))
	for _, r := range reqs {
		out = append(out, r.header.Get("Authorization"))
	}
	return out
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

func refreshProvider(t *testing.T, sellers ports.SellerRepo, mp *mpServer) *Provider {
	t.Helper()
	return newProvider(t, mp, deps{sellers: sellers})
}

// tokenMP is a MercadoPago whose OAuth token endpoint gives token and
// whose payments are approved.
func tokenMP(t *testing.T, token reply) *mpServer {
	t.Helper()
	return newMP(t, created(mpApproved)).on("/oauth/token", token)
}

func at(d time.Duration) *time.Time { t := new(fixedNow.Add(d)); return t }

const refreshed = `{"access_token":"NEW_AT","refresh_token":"NEW_RT","expires_in":15552000,"user_id":7}`

func checkoutWith(t *testing.T, p *Provider, seller *models.Seller) error {
	t.Helper()
	return p.Checkout(context.Background(), testIntent(seller.WalletID, seller.ID), legacyCharge(t, cardCheckoutData))
}

func TestSellerToken_RefreshesNearExpiryAndSaves(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := sellerWith(wallet.ID, at(2*24*time.Hour))
	sellers, savedCreds := credSellers(t, true, seller)
	mp := tokenMP(t, ok(refreshed))

	err := checkoutWith(t, refreshProvider(t, sellers, mp), seller)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if got := bearers(mp); len(got) != 1 || got[0] != "Bearer NEW_AT" {
		t.Fatalf("the payment must use the refreshed token, got %v", got)
	}
	if len(savedCreds.Values()) != 1 {
		t.Fatalf("want the new pair saved once, got %d saves", len(savedCreds.Values()))
	}
	if savedCreds.Last()[0] != '"' {
		t.Error("the new pair was saved unsealed")
	}
	saved := openCreds(t, savedCreds.Last())
	if saved.RefreshToken != "NEW_RT" || saved.PublicKey != "PK" || saved.ExpiresAt == nil || !saved.ExpiresAt.Equal(fixedNow.Add(180*24*time.Hour)) {
		t.Fatalf("want the new pair saved with its expiry and the public key kept, got %+v", saved)
	}
}

func TestSellerToken_FreshTokenIsUsedAsIs(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := sellerWith(wallet.ID, at(90*24*time.Hour))
	sellers, _ := credSellers(t, true, seller)
	mp := tokenMP(t, ok(refreshed))

	err := checkoutWith(t, refreshProvider(t, sellers, mp), seller)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if n, got := len(mp.to("/oauth/token")), bearers(mp); n != 0 || got[0] != "Bearer OLD_AT" {
		t.Fatalf("a token far from expiry must not be refreshed, got %d refreshes, %v", n, got)
	}
}

func TestSellerToken_UnknownExpiryIsRefreshedOnce(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := sellerWith(wallet.ID, nil)
	// the second checkout reads the refreshed pair, which has an expiry
	stored := withCreds(seller, models.MercadoPagoCredentials{
		PublicKey: "PK", AccessToken: "NEW_AT", RefreshToken: "NEW_RT", ProviderUserID: 7, ExpiresAt: at(180 * 24 * time.Hour),
	})
	sellers, _ := credSellers(t, true, seller, stored)
	mp := tokenMP(t, ok(refreshed))
	p := refreshProvider(t, sellers, mp)

	for range 2 {
		err := checkoutWith(t, p, seller)
		if err != nil {
			t.Fatalf("Checkout: %v", err)
		}
	}
	if n := len(mp.to("/oauth/token")); n != 1 {
		t.Fatalf("credentials without an expiry must be refreshed once, then tracked; got %d refreshes", n)
	}
}

func TestSellerToken_ExpiredAndRefreshFailsAsksToReconnect(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := sellerWith(wallet.ID, at(-time.Hour))
	sellers, _ := credSellers(t, true, seller)
	mp := tokenMP(t, reply{status: http.StatusBadRequest, body: `{"error":"invalid_grant","message":"invalid refresh_token"}`})

	err := checkoutWith(t, refreshProvider(t, sellers, mp), seller)
	var reconnect *errs.SellerReconnectRequiredError
	if !errors.As(err, &reconnect) || reconnect.SellerID != seller.ID {
		t.Fatalf("want SellerReconnectRequiredError for the seller, got %v", err)
	}
	if len(bearers(mp)) != 0 {
		t.Fatal("no payment may be attempted with an expired token")
	}
}

func TestSellerToken_StillValidAndRefreshFailsUsesCurrentToken(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := sellerWith(wallet.ID, at(24*time.Hour))
	sellers, _ := credSellers(t, true, seller)
	mp := tokenMP(t, reply{status: http.StatusInternalServerError, body: `{"message":"boom"}`})

	err := checkoutWith(t, refreshProvider(t, sellers, mp), seller)
	if err != nil {
		t.Fatalf("a failed refresh must not block a still-valid token: %v", err)
	}
	if got := bearers(mp); got[0] != "Bearer OLD_AT" {
		t.Fatalf("want the current token, got %v", got)
	}
}

func TestSellerToken_LosingTheRaceUsesTheWinnersToken(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := sellerWith(wallet.ID, at(time.Hour))
	// a concurrent refresh saved its pair first: the swap fails, and the
	// re-read finds the winner's pair
	rival := withCreds(seller, models.MercadoPagoCredentials{AccessToken: "RIVAL_AT", RefreshToken: "RIVAL_RT", ExpiresAt: at(180 * 24 * time.Hour)})
	sellers, _ := credSellers(t, false, seller, rival)
	mp := tokenMP(t, ok(refreshed))

	err := checkoutWith(t, refreshProvider(t, sellers, mp), seller)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if got := bearers(mp); got[0] != "Bearer RIVAL_AT" {
		t.Fatalf("the loser of a refresh race must use the stored winner's token, got %v", got)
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

func testVault(t *testing.T) *seal.Vault {
	t.Helper()
	v, err := seal.NewVault(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func openCreds(t *testing.T, sealed json.RawMessage) (creds models.MercadoPagoCredentials) {
	t.Helper()
	err := testVault(t).Open(sealed, &creds)
	if err != nil {
		t.Fatal(err)
	}
	return creds
}

// The tokens were encrypted while the refresh was running. Its new pair must
// still be saved: MercadoPago already killed the old one.
func TestSellerToken_SavesOverATokenEncryptedMeanwhile(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := sellerWith(wallet.ID, at(time.Hour))
	sealed := *seller
	sealed.Credentials, _ = testVault(t).Seal(openCreds(t, seller.Credentials))

	sellers := mock.Mock[ports.SellerRepo](mock.NewMockController(t))
	_ = mock.When(sellers.GetByID(mock.AnyContext(), mock.Equal(seller.ID), mock.Any[models.AppKey]())).ThenReturn(seller, nil).ThenReturn(&sealed, nil)
	_ = mock.When(sellers.ReplaceCredentials(mock.AnyContext(), mock.Equal(seller.ID), mock.Any[models.AppKey](), mock.Equal(seller.Credentials), mock.Any[json.RawMessage]())).
		ThenReturn(false, nil)
	saved := mock.Captor[json.RawMessage]()
	_ = mock.When(sellers.ReplaceCredentials(mock.AnyContext(), mock.Equal(seller.ID), mock.Any[models.AppKey](), mock.Equal(sealed.Credentials), saved.Capture())).
		ThenReturn(true, nil)
	mp := tokenMP(t, ok(refreshed))

	err := checkoutWith(t, refreshProvider(t, sellers, mp), seller)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if got := openCreds(t, saved.Last()); got.RefreshToken != "NEW_RT" {
		t.Errorf("saved %q, want the new pair", got.RefreshToken)
	}
}
