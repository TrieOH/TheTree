package secrets

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
)

const rootKeySize = 32

// The value itself never goes in the error: it would end up in the logs.
var errInvalidRootKey = errors.New("must be 32 bytes in hex (openssl rand -hex 32)")

// RootKey encrypts everything WSPR stores. Losing it loses every secret.
type RootKey []byte

// UnmarshalText reads the key while the config loads, so a bad one stops
// the boot.
func (k *RootKey) UnmarshalText(text []byte) error {
	key, err := hex.DecodeString(string(text))
	if err != nil || len(key) != rootKeySize {
		return errInvalidRootKey
	}
	*k = key
	return nil
}

// Format keeps the key out of anything printed or logged with fmt.
func (RootKey) Format(s fmt.State, _ rune) {
	_, _ = io.WriteString(s, "[root key]")
}

// LogValue keeps the key out of slog, whose JSON handler skips Format.
func (RootKey) LogValue() slog.Value {
	return slog.StringValue("[root key]")
}
