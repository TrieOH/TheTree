package crypto

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// hashPrefix starts every hash a Hasher makes. Changing how they are made, or
// the key, means a new prefix and keeping the old way to match old hashes: a
// hash can't be made again without what it hides.
const hashPrefix = "v1:"

// Hasher turns an email or a linked sign-in into a hash that can be compared,
// but not read back or guessed without the key (ADR-0030). It's what a record
// keeps of a person after their account is deleted.
type Hasher struct{ key []byte }

// NewHasher derives the hash key from a hex master key. label is whose hashes
// they are, like identityx/keyedhash/v1: another label makes others, so a
// stored hash needs its own forever.
func NewHasher(hexMasterKey, label string) (*Hasher, error) {
	master, err := hex.DecodeString(hexMasterKey)
	if err != nil {
		return nil, errors.New("hasher: the master key is not valid hex")
	}
	if len(master) != sha256.Size {
		return nil, fmt.Errorf("hasher: the master key must be %d bytes, got %d", sha256.Size, len(master))
	}
	key, err := hkdf.Key(sha256.New, master, nil, label, sha256.Size)
	if err != nil {
		return nil, fmt.Errorf("hasher: derive the key: %w", err)
	}
	return &Hasher{key: key}, nil
}

// Email hashes an email address, ignoring case and surrounding spaces as
// sign-in does.
func (h *Hasher) Email(email string) string {
	return h.sum("email", strings.ToLower(strings.TrimSpace(email)))
}

// Identity hashes an account at a sign-in provider by the id the provider
// gives it, which never changes.
func (h *Hasher) Identity(provider, subject string) string {
	return h.sum("identity", provider+"\x00"+subject)
}

// sum keeps kinds of value apart, so the same text hashed as two kinds never
// matches.
func (h *Hasher) sum(kind, value string) string {
	mac := hmac.New(sha256.New, h.key)
	mac.Write([]byte(kind + "\x00" + value))
	return hashPrefix + hex.EncodeToString(mac.Sum(nil))
}
