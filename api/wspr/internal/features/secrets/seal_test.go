package secrets

import (
	"bytes"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Pins the derivation: changing it would lock everything stored.
func TestTheRootKeyIDNeverChanges(t *testing.T) {
	assert.Equal(t, "93650a17e2a1409b", NewVault(bytes.Repeat([]byte{7}, keySize)).RootKeyID())
}

func TestVault(t *testing.T) {
	vault := NewVault(bytes.Repeat([]byte{1}, keySize))
	env, id := uuid.New(), uuid.New()

	secret := vault.SealSecret(env, "NAME", "value")
	assert.NotContains(t, string(secret.Ciphertext), "value")
	value, err := vault.OpenSecret(env, "NAME", secret)
	require.NoError(t, err)
	assert.Equal(t, "value", value)

	// A value can't be moved to another name or environment, or pass for a
	// bundle key.
	_, err = vault.OpenSecret(env, "OTHER", secret)
	require.ErrorIs(t, err, errUndecryptable)
	_, err = vault.OpenSecret(uuid.New(), "NAME", secret)
	require.ErrorIs(t, err, errUndecryptable)
	_, err = vault.OpenBundleKey(env, secret)
	require.ErrorIs(t, err, errUndecryptable)

	bundleKey := bytes.Repeat([]byte{3}, keySize)
	opened, err := vault.OpenBundleKey(id, vault.SealBundleKey(id, bundleKey))
	require.NoError(t, err)
	assert.Equal(t, bundleKey, opened)

	other := NewVault(bytes.Repeat([]byte{2}, keySize))
	assert.NotEqual(t, vault.RootKeyID(), other.RootKeyID())
	_, err = other.OpenSecret(env, "NAME", secret)
	require.ErrorContains(t, err, vault.RootKeyID(), "it says which root key is missing")
	secret.RootKeyID = other.RootKeyID()
	_, err = other.OpenSecret(env, "NAME", secret)
	require.ErrorIs(t, err, errUndecryptable)
}
