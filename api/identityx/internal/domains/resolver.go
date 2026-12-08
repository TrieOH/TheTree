package domains

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrLookupFailed means DNS gave no definitive answer (a timeout, SERVFAIL,
// a bad response). It is not proof the record is missing: callers treat it
// as "try again later", never as a failed check.
var ErrLookupFailed = errors.New("domains: dns lookup failed")

// Resolver looks up the TXT values at a name. A name with no TXT records,
// or that doesn't exist, answers no values and no error.
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// DoH resolves over DNS-over-HTTPS (the JSON API Cloudflare and Google
// serve). It asks a public resolver directly, so it works the same on
// Cloudflare Containers and on a VPS, and never sees a stale local cache.
type DoH struct {
	URL    string
	Client *http.Client
}

// NewDoH returns a DoH resolver against endpoint, e.g.
// https://cloudflare-dns.com/dns-query.
func NewDoH(endpoint string) *DoH {
	return &DoH{URL: endpoint, Client: &http.Client{Timeout: 5 * time.Second}}
}

const (
	rcodeNoError  = 0
	rcodeNXDomain = 3
	typeTXT       = 16
)

type dohResponse struct {
	Status int `json:"Status"`
	Answer []struct {
		Type int    `json:"type"`
		Data string `json:"data"`
	} `json:"Answer"`
}

func (r *DoH) LookupTXT(ctx context.Context, name string) ([]string, error) {
	q := url.Values{"name": {name}, "type": {"TXT"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLookupFailed, err)
	}
	req.Header.Set("Accept", "application/dns-json")

	res, err := r.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLookupFailed, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: resolver answered %d", ErrLookupFailed, res.StatusCode)
	}

	var body dohResponse
	err = json.NewDecoder(res.Body).Decode(&body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLookupFailed, err)
	}

	switch body.Status {
	case rcodeNXDomain:
		return nil, nil
	case rcodeNoError:
	default:
		return nil, fmt.Errorf("%w: rcode %d", ErrLookupFailed, body.Status)
	}

	var values []string
	for _, a := range body.Answer {
		if a.Type == typeTXT {
			values = append(values, joinTXT(a.Data))
		}
	}
	return values, nil
}

// joinTXT turns DoH's presentation form of a TXT record ("a" "b", each
// string quoted, long values split in 255-byte chunks) into its value.
func joinTXT(data string) string {
	data = strings.TrimSpace(data)
	if !strings.HasPrefix(data, `"`) {
		return data
	}
	var b strings.Builder
	in := false
	escaped := false
	for _, c := range data {
		switch {
		case escaped:
			b.WriteRune(c)
			escaped = false
		case c == '\\' && in:
			escaped = true
		case c == '"':
			in = !in
		case in:
			b.WriteRune(c)
		}
	}
	return b.String()
}
