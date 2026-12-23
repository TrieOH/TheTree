// Package domains is what project domain verification needs outside the
// projects feature too: hostname normalization, the challenge record, and
// the DNS lookup that proves it. The projects feature verifies on request
// and the recheck job re-verifies daily, both through here.
package domains

import (
	"crypto/rand"
	"encoding/base64"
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
	t := new(NewToken())
	return &host, t, nil
}

// Normalize turns user input into the bare hostname stored and verified:
// lowercase, punycode, no scheme, port, path, query, fragment or trailing
// dot. A URL is accepted and stripped to its host, with or without its
// scheme (example.com?ref=x too). IPs in any spelling a browser reads as
// one (127.1, 0x7f.0.0.1), single-label names (localhost) and wildcards
// are refused with ErrInvalidDomain.
func Normalize(in string) (string, error) {
	s := strings.TrimSpace(in)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", errs.ErrInvalidDomain
		}
		s = u.Hostname()
	} else if strings.ContainsAny(s, "/:?#") {
		u, err := url.Parse("//" + s)
		if err != nil {
			return "", errs.ErrInvalidDomain
		}
		s = u.Hostname()
	}
	s = strings.TrimSuffix(s, ".")

	// Lookup maps to lowercase and refuses what a hostname can't hold
	// (STD3: anything but letters, digits and hyphens, so IPv6's colons,
	// wildcards and underscores) and hyphens at a label's ends. It does not
	// check lengths or empty labels, and an IPv4 address passes it: those
	// are checked below.
	host, err := idna.Lookup.ToASCII(s)
	if err != nil {
		return "", errs.ErrInvalidDomain
	}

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
	if endsInNumber(labels[len(labels)-1]) {
		return "", errs.ErrInvalidDomain
	}
	return host, nil
}

// endsInNumber is the WHATWG URL standard's test: a host whose last label
// is all digits, or 0x and hex, is read as an IPv4 address (127.1,
// 0x7f.0.0.1, 127.000.000.001), never as a name, so it is refused like
// one.
func endsInNumber(last string) bool {
	if strings.Trim(last, "0123456789") == "" {
		return true
	}
	return strings.HasPrefix(last, "0x") && strings.Trim(last[2:], "0123456789abcdef") == ""
}

// validLabel checks what idna.Lookup leaves to DNS: a label is 1 to 63
// characters.
func validLabel(l string) bool {
	return l != "" && len(l) <= maxLabel
}
