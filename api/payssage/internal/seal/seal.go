// Package seal encrypts what the database must not hold in the open, like the
// provider tokens that can charge and refund on a seller's behalf.
package seal

import (
	"encoding/json"
	"fmt"

	"lib/crypto"
)

type Vault struct{ vault *crypto.Vault }

// NewVault takes ENCRYPTION_KEY: 32 bytes, in hex.
func NewVault(hexKey string) (*Vault, error) {
	vault, err := crypto.NewVault(hexKey)
	if err != nil {
		return nil, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	return &Vault{vault: vault}, nil
}

// Seal encrypts v's JSON. The result is a JSON string, so it fits the column
// that used to hold the object itself.
func (v *Vault) Seal(value any) (json.RawMessage, error) {
	plain, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	sealed, err := v.vault.EncryptPrivateKey(plain)
	if err != nil {
		return nil, err
	}
	return json.Marshal(sealed)
}

// Open reads what Seal wrote into out. An object is from before tokens were
// encrypted, and is read as it is.
func (v *Vault) Open(stored json.RawMessage, out any) error {
	if len(stored) > 0 && stored[0] == '"' {
		var sealed string
		err := json.Unmarshal(stored, &sealed)
		if err != nil {
			return err
		}
		stored, err = v.vault.DecryptPrivateKey(sealed)
		if err != nil {
			return fmt.Errorf("open sealed value: %w", err)
		}
	}
	return json.Unmarshal(stored, out)
}
