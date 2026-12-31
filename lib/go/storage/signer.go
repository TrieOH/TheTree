package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const region = "auto" // R2 has one, and others ignore it

// signer signs addresses the way every S3 storage checks them, which AWS calls
// Signature Version 4.
type signer struct{ keyID, secret string }

// request is what one address allows, and nothing else.
type request struct {
	method   string
	endpoint *url.URL
	path     string // of the file, bucket included
	query    url.Values
	headers  map[string]string // which have to be sent as they are here, by lower case name
	lifetime time.Duration
}

// sign gives the address of a request, that works from at on.
func (s signer) sign(r request, at time.Time) string {
	now := at.UTC().Format("20060102T150405Z")
	day, _, _ := strings.Cut(now, "T")
	scope := day + "/" + region + "/s3/aws4_request"

	headers := map[string]string{"host": r.endpoint.Host}
	maps.Copy(headers, r.headers)
	names := slices.Sorted(maps.Keys(headers))
	var signed strings.Builder
	for _, name := range names {
		signed.WriteString(name + ":" + headers[name] + "\n")
	}

	query := url.Values{
		"X-Amz-Algorithm":     {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":    {s.keyID + "/" + scope},
		"X-Amz-Date":          {now},
		"X-Amz-Expires":       {strconv.Itoa(int(r.lifetime.Seconds()))},
		"X-Amz-SignedHeaders": {strings.Join(names, ";")},
	}
	maps.Copy(query, r.query)

	path := strings.TrimRight(r.endpoint.EscapedPath(), "/") + "/" + strings.ReplaceAll(escape(r.path), "%2F", "/")
	parameters := strings.ReplaceAll(query.Encode(), "+", "%20")
	hash := sha256.Sum256([]byte(strings.Join([]string{r.method, path, parameters, signed.String(), strings.Join(names, ";"), "UNSIGNED-PAYLOAD"}, "\n")))
	toSign := strings.Join([]string{"AWS4-HMAC-SHA256", now, scope, hex.EncodeToString(hash[:])}, "\n")

	// Each step's result is the key of the next one, and the last is the signature.
	key := []byte("AWS4" + s.secret)
	for _, part := range []string{day, region, "s3", "aws4_request", toSign} {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(part))
		key = mac.Sum(nil)
	}
	return r.endpoint.Scheme + "://" + r.endpoint.Host + path + "?" + parameters + "&X-Amz-Signature=" + hex.EncodeToString(key)
}

// escape leaves only letters, digits and -_.~ as they are, which is what the
// signature is made over.
func escape(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }
