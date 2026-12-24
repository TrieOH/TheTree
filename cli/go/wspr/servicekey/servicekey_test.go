package servicekey

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newKey(t *testing.T) Derived {
	t.Helper()
	key, err := Derive(New())
	require.NoError(t, err)
	return key
}

// Pins the derivation: changing it would lock every service out.
func TestDerivationNeverChanges(t *testing.T) {
	raw := prefix + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, size))
	key, err := Derive(raw)
	require.NoError(t, err)
	assert.Equal(t, "wspr_lookup_El6uNWwg5GdXEhQs7MUM152vL02t9KQQvMQJ8GKfZRo", key.Lookup)
	assert.Equal(t, "Qzrt2sxbRydZRPqiJIPAbu_75QE4HMXf96D2-OMFhBE", base64.RawURLEncoding.EncodeToString(key.BundleKey))
}

func TestWhatIsSentGivesNothingElseAway(t *testing.T) {
	raw := New()
	key, err := Derive(raw)
	require.NoError(t, err)

	assert.NotContains(t, key.Lookup, strings.TrimPrefix(raw, prefix))
	assert.NotContains(t, key.Lookup, base64.RawURLEncoding.EncodeToString(key.BundleKey))
	_, err = Derive(key.Lookup)
	assert.ErrorIs(t, err, ErrMalformed, "a lookup value can't stand in for the key")
}

func TestMalformedKeys(t *testing.T) {
	raw := New()
	for _, bad := range []string{"", prefix, raw[1:], raw[:len(raw)-1], raw + "A", strings.TrimPrefix(raw, prefix)} {
		_, err := Derive(bad)
		assert.ErrorIs(t, err, ErrMalformed, "%q", bad)
	}
}

func TestAKeyReadFromAFileKeepsWorking(t *testing.T) {
	raw := New()
	want, err := Derive(raw)
	require.NoError(t, err)
	got, err := Derive(raw + "\n")
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestBundle(t *testing.T) {
	key, id := newKey(t), uuid.New()
	secrets := map[string]string{"A": "1", "EMPTY": "", "JSON": "{\"a\":\"é\n\"}"}
	sealed, err := Seal(key.BundleKey, id, 5, secrets)
	require.NoError(t, err)

	opened, err := Open(key.BundleKey, id, 5, sealed)
	require.NoError(t, err)
	assert.Equal(t, secrets, opened)

	t.Run("another key", func(t *testing.T) {
		_, err := Open(newKey(t).BundleKey, id, 5, sealed)
		require.ErrorIs(t, err, ErrUndecryptable)
	})
	t.Run("another key ID", func(t *testing.T) {
		_, err := Open(key.BundleKey, uuid.New(), 5, sealed)
		require.ErrorIs(t, err, ErrUndecryptable)
	})
	t.Run("another version", func(t *testing.T) {
		_, err := Open(key.BundleKey, id, 6, sealed)
		require.ErrorIs(t, err, ErrUndecryptable)
	})
	t.Run("any byte changed", func(t *testing.T) {
		for i := range sealed {
			changed := bytes.Clone(sealed)
			changed[i] ^= 1
			_, err := Open(key.BundleKey, id, 5, changed)
			require.ErrorIs(t, err, ErrUndecryptable)
		}
	})
	t.Run("cut short", func(t *testing.T) {
		for i := range sealed {
			_, err := Open(key.BundleKey, id, 5, sealed[:i])
			require.ErrorIs(t, err, ErrUndecryptable)
		}
	})
	t.Run("no secrets", func(t *testing.T) {
		sealed, err := Seal(key.BundleKey, id, 1, map[string]string{})
		require.NoError(t, err)
		opened, err := Open(key.BundleKey, id, 1, sealed)
		require.NoError(t, err)
		assert.Empty(t, opened)
	})
}
