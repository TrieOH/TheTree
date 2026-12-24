package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// HashHMACSHA256 returns the first 16 hex chars of HMAC-SHA256(value, secret)
// for public /verify/{hash} URLs.
func HashHMACSHA256(value string, secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(value))
	sum := mac.Sum(nil)
	return hex.EncodeToString(sum)[:16]
}
