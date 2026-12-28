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

	"payssage/gen/errs"
	"payssage/internal/seal"
	"payssage/models"
)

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
	return p.Checkout(context.Background(), testIntent(seller.WalletID, seller.ID), cardCharge())
}

func TestSellerToken_RefreshesNearExpiryAndSaves(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := sellerWith(wallet.ID, at(2*24*time.Hour))
	db := newDB(t, seller)
	mp := tokenMP(t, ok(refreshed))

	err := checkoutWith(t, newProvider(t, mp, db), seller)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if got := bearers(mp); len(got) != 1 || got[0] != "Bearer NEW_AT" {
		t.Fatalf("the payment must use the refreshed token, got %v", got)
	}
	stored := db.credentials(seller.ID)
	if stored[0] != '"' {
		t.Error("the new pair was saved unsealed")
	}
	saved := openCreds(t, stored)
	if saved.RefreshToken != "NEW_RT" || saved.PublicKey != "PK" || saved.ExpiresAt == nil || !saved.ExpiresAt.Equal(fixedNow.Add(180*24*time.Hour)) {
		t.Fatalf("want the new pair saved with its expiry and the public key kept, got %+v", saved)
	}
}

func TestSellerToken_FreshTokenIsUsedAsIs(t *testing.T) {
	frozenClock(t)
	wallet := &models.Wallet{ID: uuid.New()}
	seller := sellerWith(wallet.ID, at(90*24*time.Hour))
	mp := tokenMP(t, ok(refreshed))

	err := checkoutWith(t, newProvider(t, mp, newDB(t, seller)), seller)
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
	mp := tokenMP(t, ok(refreshed))
	p := newProvider(t, mp, newDB(t, seller))

	for range 2 { // the second one reads the refreshed pair, which has an expiry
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
	mp := tokenMP(t, reply{status: http.StatusBadRequest, body: `{"error":"invalid_grant","message":"invalid refresh_token"}`})

	err := checkoutWith(t, newProvider(t, mp, newDB(t, seller)), seller)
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
	mp := tokenMP(t, reply{status: http.StatusInternalServerError, body: `{"message":"boom"}`})

	err := checkoutWith(t, newProvider(t, mp, newDB(t, seller)), seller)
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
	db := newDB(t, seller)
	// a concurrent refresh saves its pair while MercadoPago answers this one
	//nolint:gosec // test fixture, not a real credential
	rival, _ := json.Marshal(models.MercadoPagoCredentials{AccessToken: "RIVAL_AT", RefreshToken: "RIVAL_RT", ExpiresAt: at(180 * 24 * time.Hour)})
	mp := tokenMP(t, reply{status: http.StatusOK, body: refreshed, during: func() { db.replaceCredentials(seller.ID, rival) }})

	err := checkoutWith(t, newProvider(t, mp, db), seller)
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
	sealed, err := testVault(t).Seal(openCreds(t, seller.Credentials))
	if err != nil {
		t.Fatal(err)
	}
	db := newDB(t, seller)
	mp := tokenMP(t, reply{status: http.StatusOK, body: refreshed, during: func() { db.replaceCredentials(seller.ID, sealed) }})

	err = checkoutWith(t, newProvider(t, mp, db), seller)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if got := openCreds(t, db.credentials(seller.ID)); got.RefreshToken != "NEW_RT" {
		t.Errorf("saved %q, want the new pair", got.RefreshToken)
	}
}
