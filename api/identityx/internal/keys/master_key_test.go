package keys

import (
	"context"
	"strings"
	"testing"
	"time"

	"IdentityX/internal/testseed"
	"IdentityX/models"
	"lib/crypto"
)

func newVault(t *testing.T, hex string) *crypto.Vault {
	t.Helper()
	v, err := crypto.NewVault(hex)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	return v
}

func TestCheckMasterKey(t *testing.T) {
	w := testseed.New(t)
	w.SigningKey(nil) // sealed with testseed.Vault

	err := NewManager(w.DB, Config{Vault: testseed.Vault}).CheckMasterKey(context.Background())
	if err != nil {
		t.Fatalf("want the master key to open its own keys, got %v", err)
	}
	err = NewManager(w.DB, Config{Vault: newVault(t, strings.Repeat("cd", 32))}).CheckMasterKey(context.Background())
	if err == nil || !strings.Contains(err.Error(), "ENCRYPTION_KEY") {
		t.Fatalf("want an ENCRYPTION_KEY error for a different master key, got %v", err)
	}
}

// A boot checks the key it already loaded, without asking the database again.
func TestStartChecksTheLoadedMasterKey(t *testing.T) {
	sealer := newVault(t, strings.Repeat("ab", 32))
	kp, err := sealer.GenerateKeyPair(string(models.SigningCryptoKeyType))
	if err != nil {
		t.Fatal(err)
	}
	far := new(time.Now().Add(1000 * time.Hour))
	loaded := Loaded{Active: []models.CryptoKey{
		{Type: models.SigningCryptoKeyType, EncryptedPrivateKey: kp.EncryptedPrivate, ExpiresAt: far},
		{Type: models.EncryptionCryptoKeyType, ExpiresAt: far},
	}}
	// A nil DB: any query would panic.
	err = NewManager(nil, Config{Vault: sealer}).Start(context.Background(), loaded)
	if err != nil {
		t.Errorf("Start with the right master key: %v", err)
	}
	err = NewManager(nil, Config{Vault: newVault(t, strings.Repeat("cd", 32))}).Start(context.Background(), loaded)
	if err == nil || !strings.Contains(err.Error(), "ENCRYPTION_KEY") {
		t.Errorf("Start with another master key = %v, want an ENCRYPTION_KEY error", err)
	}
}
