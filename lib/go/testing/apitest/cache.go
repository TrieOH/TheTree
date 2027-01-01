package apitest

import (
	"slices"
	"strings"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/testclient"
)

// The edge keeps a page, and throws it away, as the headers of an answer say.
// These checks read them, from a client's LastResponse.

// IsCached checks that the edge keeps an answer, under a tag that can purge it.
func (s *Suite) IsCached(res testclient.Answer) {
	s.Helper()
	if !strings.Contains(res.Header.Get("CDN-Cache-Control"), "max-age=") || len(tags(res, httpcache.TagHeader)) == 0 {
		s.Fatalf("%s isn't cached: %v", res.Request(), res.Header)
	}
}

// NotCached checks that nobody keeps an answer.
func (s *Suite) NotCached(res testclient.Answer) {
	s.Helper()
	if !strings.Contains(res.Header.Get("Cache-Control"), "no-store") || res.Header.Get("CDN-Cache-Control") != "" {
		s.Fatalf("%s is cached: %v", res.Request(), res.Header)
	}
}

// IsPurgedBy checks that a change makes the edge throw a cached answer away: it
// purges a tag that the answer is kept under.
func (s *Suite) IsPurgedBy(cached, change testclient.Answer) {
	s.Helper()
	s.IsCached(cached)
	kept, purged := tags(cached, httpcache.TagHeader), tags(change, httpcache.PurgeHeader)
	if !slices.ContainsFunc(kept, func(tag string) bool { return slices.Contains(purged, tag) }) {
		s.Fatalf("%s is kept under %q, and %s purges %q", cached.Request(), kept, change.Request(), purged)
	}
}

func tags(res testclient.Answer, header string) []string {
	return strings.FieldsFunc(res.Header.Get(header), func(r rune) bool { return r == ',' || r == ' ' })
}
