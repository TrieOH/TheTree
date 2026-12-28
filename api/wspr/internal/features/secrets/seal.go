package secrets

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"wspr/gen/db"
)

const keySize = 32

var errUndecryptable = errors.New("can't decrypt: it was changed, or this is the wrong key")

// HashLookup is how a lookup value is stored, so the database can't be used
// to fetch bundles. It needs no salt: a lookup value is 32 random bytes.
func HashLookup(lookup string) []byte {
	sum := sha256.Sum256([]byte(lookup))
	return sum[:]
}

// Vault encrypts with the root key: the secrets and the bundle keys WSPR stores.
// What services see is in trieoh.com/wspr/servicekey.
type Vault struct {
	id   string
	aead cipher.AEAD
}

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

// Binding each ciphertext's AAD to (environmentID, name) or keyID prevents
// swapping encrypted rows across environments, names, or keys in the database.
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

// Check stops the boot when something stored needs another root key.
// Without it, a wrong key would only show when a service can't start.
func (v *Vault) Check(ctx context.Context, queries *db.DB) error {
	others, err := queries.ListOtherRootKeyIDs(ctx, v.RootKeyID())
	if err != nil {
		return err
	}
	if len(others) > 0 {
		return fmt.Errorf("WSPR_ROOT_KEY is root key %s, but the database has rows encrypted with %s", v.RootKeyID(), strings.Join(others, ", "))
	}
	return nil
}
