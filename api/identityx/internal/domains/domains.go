// Package domains is what project domain verification needs outside the
// projects feature too: hostname normalization, the challenge record, and
// the DNS lookup that proves it. The projects feature verifies on request
// and the recheck job re-verifies daily, both through here.
package domains

import (
	"crypto/rand"
	"encoding/base64"
	"net"
	"net/url"
	"slices"
	"strings"

	"IdentityX/errs"
	"IdentityX/models"

	"golang.org/x/net/idna"
)

const (
	// RecordPrefix is the label the challenge TXT record lives under, so it
	// never clashes with the host's own records (a CNAME, say).
	RecordPrefix = "_identityx-challenge."
	valuePrefix  = "idx-verify="
	maxHostname  = 253
	maxLabel     = 63
)

// ChallengeRecord is the TXT record proving domain with token.
func ChallengeRecord(domain, token string) models.DomainRecord {
	return models.DomainRecord{Type: "TXT", Name: RecordName(domain), Value: RecordValue(token)}
}

// RecordName is where domain's challenge record lives.
func RecordName(domain string) string { return RecordPrefix + domain }

// RecordValue is the TXT value carrying token.
func RecordValue(token string) string { return valuePrefix + token }

// Proves reports whether the TXT values found carry token's record.
func Proves(values []string, token string) bool {
	return slices.Contains(values, RecordValue(token))
}

// NewToken returns a fresh challenge token: 32 random bytes, URL-safe.
func NewToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read never fails
	return base64.RawURLEncoding.EncodeToString(b)
}

// Register prepares an optional domain for storage: its normalized
// hostname and a fresh challenge token, or two nils when raw is empty.
func Register(raw *string) (domain, token *string, err error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil, nil
	}
	host, err := Normalize(*raw)
	if err != nil {
		return nil, nil, err
	}
	t := NewToken()
	return &host, &t, nil
}

// Normalize turns user input into the bare hostname stored and verified:
// lowercase, punycode, no scheme, port, path or trailing dot. A URL is
// accepted and stripped to its host. IPs, single-label names (localhost)
// and wildcards are refused with ErrInvalidDomain.
func Normalize(in string) (string, error) {
	s := strings.TrimSpace(in)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", errs.ErrInvalidDomain
		}
		s = u.Hostname()
	} else if strings.ContainsAny(s, "/:") {
		u, err := url.Parse("//" + s)
		if err != nil {
			return "", errs.ErrInvalidDomain
		}
		s = u.Hostname()
	}
	s = strings.TrimSuffix(s, ".")

	if s == "" || net.ParseIP(s) != nil {
		return "", errs.ErrInvalidDomain
	}
	host, err := idna.Lookup.ToASCII(s)
	if err != nil {
		return "", errs.ErrInvalidDomain
	}
	host = strings.ToLower(host)

	if len(host) > maxHostname {
		return "", errs.ErrInvalidDomain
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return "", errs.ErrInvalidDomain
	}
	for _, l := range labels {
		if !validLabel(l) {
			return "", errs.ErrInvalidDomain
		}
	}
	return host, nil
}

func validLabel(l string) bool {
	if l == "" || len(l) > maxLabel || l[0] == '-' || l[len(l)-1] == '-' {
		return false
	}
	for _, c := range l {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}
