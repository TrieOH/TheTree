package seal

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newKey(t *testing.T) ServiceKey {
	t.Helper()
	key, err := DeriveServiceKey(NewServiceKey())
	require.NoError(t, err)
	return key
}

// Pins the derivation: changing it would lock every service out.
func TestDerivationNeverChanges(t *testing.T) {
	raw := servicePrefix + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, keySize))
	key, err := DeriveServiceKey(raw)
	require.NoError(t, err)
	assert.Equal(t, "wspr_lookup_El6uNWwg5GdXEhQs7MUM152vL02t9KQQvMQJ8GKfZRo", key.Lookup)
	assert.Equal(t, "Qzrt2sxbRydZRPqiJIPAbu_75QE4HMXf96D2-OMFhBE", base64.RawURLEncoding.EncodeToString(key.BundleKey))
	assert.Equal(t, "93650a17e2a1409b", NewVault(bytes.Repeat([]byte{7}, keySize)).RootKeyID())
}

func TestWhatIsSentGivesNothingElseAway(t *testing.T) {
	raw := NewServiceKey()
	key, err := DeriveServiceKey(raw)
	require.NoError(t, err)

	assert.NotContains(t, key.Lookup, strings.TrimPrefix(raw, servicePrefix))
	assert.NotContains(t, key.Lookup, base64.RawURLEncoding.EncodeToString(key.BundleKey))
	_, err = DeriveServiceKey(key.Lookup)
	assert.ErrorIs(t, err, ErrMalformedKey, "a lookup value can't stand in for the key")
}

func TestMalformedKeys(t *testing.T) {
	raw := NewServiceKey()
	for _, bad := range []string{"", servicePrefix, raw[1:], raw[:len(raw)-1], raw + "A", strings.TrimPrefix(raw, servicePrefix)} {
		_, err := DeriveServiceKey(bad)
		assert.ErrorIs(t, err, ErrMalformedKey, "%q", bad)
	}
}

func TestAKeyReadFromAFileKeepsWorking(t *testing.T) {
	raw := NewServiceKey()
	want, err := DeriveServiceKey(raw)
	require.NoError(t, err)
	got, err := DeriveServiceKey(raw + "\n")
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestBundle(t *testing.T) {
	key, id := newKey(t), uuid.New()
	secrets := map[string]string{"A": "1", "EMPTY": "", "JSON": "{\"a\":\"é\n\"}"}
	sealed, err := SealBundle(key.BundleKey, id, 5, secrets)
	require.NoError(t, err)

	opened, err := OpenBundle(key.BundleKey, id, 5, sealed)
	require.NoError(t, err)
	assert.Equal(t, secrets, opened)

	t.Run("another key", func(t *testing.T) {
		_, err := OpenBundle(newKey(t).BundleKey, id, 5, sealed)
		require.ErrorIs(t, err, errUndecryptable)
	})
	t.Run("another key ID", func(t *testing.T) {
		_, err := OpenBundle(key.BundleKey, uuid.New(), 5, sealed)
		require.ErrorIs(t, err, errUndecryptable)
	})
	t.Run("another version", func(t *testing.T) {
		_, err := OpenBundle(key.BundleKey, id, 6, sealed)
		require.ErrorIs(t, err, errUndecryptable)
	})
	t.Run("any byte changed", func(t *testing.T) {
		for i := range sealed {
			changed := bytes.Clone(sealed)
			changed[i] ^= 1
			_, err := OpenBundle(key.BundleKey, id, 5, changed)
			require.ErrorIs(t, err, errUndecryptable)
		}
	})
	t.Run("cut short", func(t *testing.T) {
		for i := range sealed {
			_, err := OpenBundle(key.BundleKey, id, 5, sealed[:i])
			require.ErrorIs(t, err, errUndecryptable)
		}
	})
	t.Run("no secrets", func(t *testing.T) {
		sealed, err := SealBundle(key.BundleKey, id, 1, map[string]string{})
		require.NoError(t, err)
		opened, err := OpenBundle(key.BundleKey, id, 1, sealed)
		require.NoError(t, err)
		assert.Empty(t, opened)
	})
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

	bundleKey := newKey(t).BundleKey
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
