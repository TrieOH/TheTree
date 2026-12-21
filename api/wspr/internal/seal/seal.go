// Package seal is WSPR's cryptography: service keys, the bundles they open,
// and what the root key encrypts. The client uses it too, so it imports only
// the standard library.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"uuid"
)

const (
	servicePrefix = "wspr_svc_"
	lookupPrefix  = "wspr_lookup_"
	keySize       = 32
)

var (
	ErrMalformedKey  = errors.New("this isn't a WSPR service key: they start with " + servicePrefix)
	errUndecryptable = errors.New("can't decrypt: it was changed, or this is the wrong key")
)

// NewServiceKey is a fresh service key. Only the service keeps it.
func NewServiceKey() string {
	return servicePrefix + base64.RawURLEncoding.EncodeToString(randomKey())
}

// ServiceKey is the two values derived from a service key. Neither gives
// away the other, or the key.
type ServiceKey struct {
	// Lookup is what the service sends to find its bundle. Whoever sees it
	// can fetch the bundle, but not open it.
	Lookup string
	// BundleKey encrypts the bundle.
	BundleKey []byte
}

func DeriveServiceKey(raw string) (ServiceKey, error) {
	encoded, ok := strings.CutPrefix(raw, servicePrefix)
	secret, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if !ok || err != nil || len(secret) != keySize {
		return ServiceKey{}, ErrMalformedKey
	}
	return ServiceKey{
		Lookup:    lookupPrefix + base64.RawURLEncoding.EncodeToString(derive(secret, "wspr:lookup:v1", keySize)),
		BundleKey: derive(secret, "wspr:bundle:v1", keySize),
	}, nil
}

// HashLookup is how a lookup value is stored, so the database can't be used
// to fetch bundles. It needs no salt: a lookup value is 32 random bytes.
func HashLookup(lookup string) []byte {
	sum := sha256.Sum256([]byte(lookup))
	return sum[:]
}

// SealBundle encrypts an environment's secrets for one service key. The
// key's ID and the version are bound to it, so neither can be swapped.
func SealBundle(bundleKey []byte, keyID uuid.UUID, version int64, secrets map[string]string) ([]byte, error) {
	plaintext, err := json.Marshal(secrets)
	if err != nil {
		return nil, err
	}
	return encrypt(aead(bundleKey), plaintext, bundleData(keyID, version)), nil
}

func OpenBundle(bundleKey []byte, keyID uuid.UUID, version int64, ciphertext []byte) (map[string]string, error) {
	plaintext, err := aead(bundleKey).Open(nil, nil, ciphertext, bundleData(keyID, version))
	if err != nil {
		return nil, errUndecryptable
	}
	var secrets map[string]string
	err = json.Unmarshal(plaintext, &secrets)
	return secrets, err
}

func bundleData(keyID uuid.UUID, version int64) []byte {
	return []byte("wspr:bundle:v1|" + keyID.String() + "|" + strconv.FormatInt(version, 10))
}

// Vault encrypts what WSPR stores, under the root key.
type Vault struct {
	id   string
	aead cipher.AEAD
}

// Sealed is an encrypted value, with the ID of the root key that opens it.
type Sealed struct {
	RootKeyID  string
	Ciphertext []byte
}

func NewVault(rootKey []byte) *Vault {
	return &Vault{
		id:   hex.EncodeToString(derive(rootKey, "wspr:root-key-id:v1", 8)),
		aead: aead(derive(rootKey, "wspr:root-encryption:v1", keySize)),
	}
}

// RootKeyID names the root key without giving any of it away.
func (v *Vault) RootKeyID() string { return v.id }

func (v *Vault) SealSecret(environmentID uuid.UUID, name, value string) Sealed {
	return v.seal([]byte(value), secretData(environmentID, name))
}

func (v *Vault) OpenSecret(environmentID uuid.UUID, name string, s Sealed) (string, error) {
	value, err := v.open(s, secretData(environmentID, name))
	return string(value), err
}

func (v *Vault) SealBundleKey(keyID uuid.UUID, bundleKey []byte) Sealed {
	return v.seal(bundleKey, bundleKeyData(keyID))
}

func (v *Vault) OpenBundleKey(keyID uuid.UUID, s Sealed) ([]byte, error) {
	return v.open(s, bundleKeyData(keyID))
}

func secretData(environmentID uuid.UUID, name string) []byte {
	return []byte("wspr:secret:v1|" + environmentID.String() + "|" + name)
}

func bundleKeyData(keyID uuid.UUID) []byte {
	return []byte("wspr:bundle-key:v1|" + keyID.String())
}

func (v *Vault) seal(plaintext, data []byte) Sealed {
	return Sealed{RootKeyID: v.id, Ciphertext: encrypt(v.aead, plaintext, data)}
}

func (v *Vault) open(s Sealed, data []byte) ([]byte, error) {
	if s.RootKeyID != v.id {
		return nil, fmt.Errorf("encrypted with root key %s, but this server has %s", s.RootKeyID, v.id)
	}
	plaintext, err := v.aead.Open(nil, nil, s.Ciphertext, data)
	if err != nil {
		return nil, errUndecryptable
	}
	return plaintext, nil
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

func derive(secret []byte, info string, size int) []byte {
	key, err := hkdf.Key(sha256.New, secret, nil, info, size)
	if err != nil {
		panic(err) // only for sizes over 8 KiB
	}
	return key
}

func randomKey() []byte {
	b := make([]byte, keySize)
	_, _ = rand.Read(b) // never fails: it crashes the process instead
	return b
}
