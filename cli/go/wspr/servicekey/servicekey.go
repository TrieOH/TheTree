// Package servicekey is what a service and WSPR's server agree on: the key a
// service holds, the two values derived from it, and the bundle of secrets it
// opens. Both sides use this code, so they can't disagree.
package servicekey

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"uuid"
)

const (
	prefix       = "wspr_svc_"
	lookupPrefix = "wspr_lookup_"
	size         = 32
)

var (
	ErrMalformed     = errors.New("this isn't a WSPR service key: they start with " + prefix)
	errUndecryptable = errors.New("can't decrypt: it was changed, or this is the wrong key")
)

// New is a fresh service key. Only the service keeps it.
func New() string {
	return prefix + base64.RawURLEncoding.EncodeToString(randomKey())
}

// Derived is the two values derived from a service key. Neither gives
// away the other, or the key.
type Derived struct {
	// Lookup is what the service sends to find its bundle. Whoever sees it
	// can fetch the bundle, but not open it.
	Lookup string
	// BundleKey encrypts the bundle.
	BundleKey []byte
}

func Derive(raw string) (Derived, error) {
	encoded, ok := strings.CutPrefix(raw, prefix)
	secret, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if !ok || err != nil || len(secret) != size {
		return Derived{}, ErrMalformed
	}
	return Derived{
		Lookup:    lookupPrefix + base64.RawURLEncoding.EncodeToString(derive(secret, "wspr:lookup:v1")),
		BundleKey: derive(secret, "wspr:bundle:v1"),
	}, nil
}

// Seal encrypts an environment's secrets for one service key. The
// key's ID and the version are bound to it, so neither can be swapped.
func Seal(bundleKey []byte, keyID uuid.UUID, version int64, secrets map[string]string) ([]byte, error) {
	plaintext, err := json.Marshal(secrets)
	if err != nil {
		return nil, err
	}
	return encrypt(aead(bundleKey), plaintext, boundTo(keyID, version)), nil
}

func Open(bundleKey []byte, keyID uuid.UUID, version int64, ciphertext []byte) (map[string]string, error) {
	plaintext, err := aead(bundleKey).Open(nil, nil, ciphertext, boundTo(keyID, version))
	if err != nil {
		return nil, errUndecryptable
	}
	var secrets map[string]string
	err = json.Unmarshal(plaintext, &secrets)
	return secrets, err
}

func boundTo(keyID uuid.UUID, version int64) []byte {
	return []byte("wspr:bundle:v1|" + keyID.String() + "|" + strconv.FormatInt(version, 10))
}

// aead is AES-256-GCM. It makes a random nonce for each value and puts it
// in front of the ciphertext.
func aead(key []byte) cipher.AEAD {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // every key here is 32 bytes
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err) // only for a cipher that isn't AES
	}
	return gcm
}

// encrypt binds data to the ciphertext: opening it takes the same data.
func encrypt(a cipher.AEAD, plaintext, data []byte) []byte {
	return a.Seal(nil, nil, plaintext, data) //nolint:gosec // no fixed nonce: this AEAD makes a random one and refuses any other
}

func derive(secret []byte, info string) []byte {
	key, err := hkdf.Key(sha256.New, secret, nil, info, size)
	if err != nil {
		panic(err) // only for sizes over 8 KiB
	}
	return key
}

func randomKey() []byte {
	b := make([]byte, size)
	_, _ = rand.Read(b) // never fails: it crashes the process instead
	return b
}
