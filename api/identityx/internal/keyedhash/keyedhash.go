// Package keyedhash turns an email or a linked sign-in into a hash that can be compared but not
// read back or guessed without the key (ADR-0030). It's what a record keeps
// of a person after their account is deleted.
package keyedhash

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// The subkey's label and the prefix of every hash made with it. Changing the
// key means a new pair, while the old subkey stays to match old hashes: a
// hash can't be made again without the email.
const (
	subkeyLabel = "identityx/keyedhash/v1"
	hashPrefix  = "v1:"
)

type Hasher struct{ key []byte }

// New derives the hash key from the hex master key (ENCRYPTION_KEY). The
// boot already proves that key is the one the database was sealed with
// (keys.CheckMasterKey), so it can't change unnoticed, which would make every
// stored hash useless. HMAC_SECRET can.
func New(hexMasterKey string) (*Hasher, error) {
	master, err := hex.DecodeString(hexMasterKey)
	if err != nil {
		return nil, errors.New("keyedhash: the master key is not valid hex")
	}
	if len(master) != sha256.Size {
		return nil, fmt.Errorf("keyedhash: the master key must be %d bytes, got %d", sha256.Size, len(master))
	}
	key, err := hkdf.Key(sha256.New, master, nil, subkeyLabel, sha256.Size)
	if err != nil {
		return nil, fmt.Errorf("keyedhash: derive the key: %w", err)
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
