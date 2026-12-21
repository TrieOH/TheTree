// Package wsprcrypto implements WSPR's key derivation and AES-256-GCM encryption.
// It has zero database dependencies so both wspr-server and the wspr CLI can import it.
package wsprcrypto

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
	"uuid"
)

const (
	hkdfLookupInfo = "wspr:key-lookup:v1"
	hkdfBundleInfo = "wspr:bundle-key:v1"
)

// ParseRootKey decodes a 32-byte hex root key.
func ParseRootKey(hexKey string) ([]byte, error) {
	if hexKey == "" {
		return nil, errors.New("WSPR_ROOT_KEY is empty")
	}
	key, err := hex.DecodeString(hexKey)
	if err != nil {
		return nil, fmt.Errorf("WSPR_ROOT_KEY invalid hex: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("WSPR_ROOT_KEY must be 32 bytes, got %d", len(key))
	}
	return key, nil
}

// GenerateServiceKey generates a fresh raw service key and derives its lookup hash and 32-byte bundle key.
func GenerateServiceKey(envSlug string) (rawKey, lookupHash string, bundleKey []byte, err error) {
	rnd := make([]byte, 32)
	if _, err := rand.Read(rnd); err != nil {
		return "", "", nil, fmt.Errorf("rand: %w", err)
	}
	rawKey = fmt.Sprintf("wspr_v1_%s_%s", envSlug, base64.RawURLEncoding.EncodeToString(rnd))
	lookupHash, bundleKey, err = DeriveServiceKey(rawKey)
	if err != nil {
		return "", "", nil, err
	}
	return rawKey, lookupHash, bundleKey, nil
}

// DeriveServiceKey derives the lookup hash (hex) and 32-byte AES-256-GCM bundle key from a raw service key using stdlib crypto/hkdf.
func DeriveServiceKey(rawKey string) (lookupHash string, bundleKey []byte, err error) {
	if rawKey == "" {
		return "", nil, errors.New("empty service key")
	}
	lk, err := hkdf.Key(sha256.New, []byte(rawKey), nil, hkdfLookupInfo, 32)
	if err != nil {
		return "", nil, fmt.Errorf("hkdf lookup: %w", err)
	}
	bk, err := hkdf.Key(sha256.New, []byte(rawKey), nil, hkdfBundleInfo, 32)
	if err != nil {
		return "", nil, fmt.Errorf("hkdf bundle: %w", err)
	}
	return hex.EncodeToString(lk), bk, nil
}

func SealAESGCM(key, plaintext, aad []byte) (nonce, ciphertext []byte, err error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	ciphertext = gcm.Seal(nil, nonce, plaintext, aad)
	return nonce, ciphertext, nil
}

func OpenAESGCM(key, nonce, ciphertext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("invalid nonce size")
	}
	return gcm.Open(nil, nonce, ciphertext, aad)
}

func SecretAAD(envID uuid.UUID, name string) []byte {
	return []byte("wspr:secret:v1|" + envID.String() + "|" + name)
}

func BundleKeyAAD(keyID uuid.UUID) []byte {
	return []byte("wspr:bundle-key:v1|" + keyID.String())
}

func BundleAAD(keyID uuid.UUID, version int64) []byte {
	return []byte("wspr:bundle:v1|" + keyID.String() + "|" + strconv.FormatInt(version, 10))
}

func IdxAPIKeyAAD() []byte {
	return []byte("wspr:idx-api-key:v1")
}

// BundlePayload is the plaintext JSON encrypted inside a bundle.
type BundlePayload struct {
	Secrets map[string]string `json:"secrets"`
}

// SealBundle encrypts a map of secrets under bundleKey with keyID and version as AAD.
func SealBundle(bundleKey []byte, keyID uuid.UUID, version int64, secrets map[string]string) (nonceB64, ciphertextB64 string, err error) {
	if secrets == nil {
		secrets = map[string]string{}
	}
	plain, err := json.Marshal(BundlePayload{Secrets: secrets})
	if err != nil {
		return "", "", err
	}
	nonce, ct, err := SealAESGCM(bundleKey, plain, BundleAAD(keyID, version))
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(nonce), base64.StdEncoding.EncodeToString(ct), nil
}

// OpenBundle decrypts a bundle using bundleKey with keyID and version as AAD.
func OpenBundle(bundleKey []byte, keyID uuid.UUID, version int64, nonceB64, ciphertextB64 string) (map[string]string, error) {
	nonce, err := base64.StdEncoding.DecodeString(nonceB64)
	if err != nil {
		return nil, fmt.Errorf("decode nonce: %w", err)
	}
	ct, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil {
		return nil, fmt.Errorf("decode ciphertext: %w", err)
	}
	plain, err := OpenAESGCM(bundleKey, nonce, ct, BundleAAD(keyID, version))
	if err != nil {
		return nil, fmt.Errorf("decrypt bundle: %w", err)
	}
	var payload BundlePayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return nil, fmt.Errorf("unmarshal bundle: %w", err)
	}
	if payload.Secrets == nil {
		payload.Secrets = map[string]string{}
	}
	return payload.Secrets, nil
}

// GenerateSessionToken generates a random admin session token and its SHA-256 hash.
func GenerateSessionToken() (raw string, hash []byte, err error) {
	rnd := make([]byte, 32)
	if _, err := rand.Read(rnd); err != nil {
		return "", nil, err
	}
	raw = "wspr_adm_" + base64.RawURLEncoding.EncodeToString(rnd)
	sum := sha256.Sum256([]byte(raw))
	return raw, sum[:], nil
}

func HashSessionToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
