package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
)

// Fingerprint turns something private, like a document, into bytes that only
// match themselves. Without the key nobody can test a guess.
func (v *Vault) Fingerprint(parts ...string) []byte {
	mac := hmac.New(sha256.New, v.mac)
	for _, part := range parts {
		_, _ = fmt.Fprintf(mac, "%d:%s", len(part), strings.ToLower(part))
	}
	return mac.Sum(nil)
}

// Seal encrypts v's JSON. The result is a JSON string, so it fits the column
// that used to hold the object itself.
func (v *Vault) Seal(value any) (json.RawMessage, error) {
	plain, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	sealed, err := v.EncryptPrivateKey(plain)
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
		stored, err = v.DecryptPrivateKey(sealed)
		if err != nil {
			return fmt.Errorf("open sealed value: %w", err)
		}
	}
	return json.Unmarshal(stored, out)
}
