package keys

import (
	"context"
	"strings"
	"testing"
	"uuid"

	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

func newVault(t *testing.T, hex string) *crypto.Vault {
	t.Helper()
	v, err := crypto.NewVault(hex)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	return v
}

// sealedWith is a keys repo whose platform signing key is sealed by v.
func sealedWith(t *testing.T, v *crypto.Vault) ports.CryptoKeysRepo {
	t.Helper()
	kp, err := v.GenerateKeyPair(string(models.SigningCryptoKeyType))
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	keys := mock.Mock[ports.CryptoKeysRepo](mock.NewMockController(t))
	_ = mock.When(keys.GetActive(mock.AnyContext(), mock.Equal(models.SigningCryptoKeyType), mock.Equal[*uuid.UUID](nil))).
		ThenReturn(&models.CryptoKey{EncryptedPrivateKey: kp.EncryptedPrivate}, nil)
	return keys
}

func TestCheckMasterKeyOpensKeysSealedWithIt(t *testing.T) {
	v := newVault(t, strings.Repeat("ab", 32))
	m := NewManager(sealedWith(t, v), nil, Config{Vault: v})

	err := m.CheckMasterKey(context.Background())
	if err != nil {
		t.Fatalf("want the master key to open its own keys, got %v", err)
	}
}

func TestCheckMasterKeyFailsWithAnotherKey(t *testing.T) {
	sealer := newVault(t, strings.Repeat("ab", 32))
	m := NewManager(sealedWith(t, sealer), nil, Config{Vault: newVault(t, strings.Repeat("cd", 32))})

	err := m.CheckMasterKey(context.Background())
	if err == nil || !strings.Contains(err.Error(), "ENCRYPTION_KEY") {
		t.Fatalf("want an ENCRYPTION_KEY error for a different master key, got %v", err)
	}
}
