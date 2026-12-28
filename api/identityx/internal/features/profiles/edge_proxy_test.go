package profiles_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"

	"github.com/TrieOH/ts/kit/httpcache"
)

type idxEdgeEntry struct {
	status int
	body   []byte
	tags   []string
}

// idxEdgeProxy models Cloudflare Workers Caching + gateway() from
// lib/ts/container-budget/src/edge.ts: caches 200 GETs that carry
// CDN-Cache-Control and evicts entries matching Cache-Purge-Tag on 2xx writes.
type idxEdgeProxy struct {
	origin     http.Handler
	entries    map[string]idxEdgeEntry
	originHits atomic.Int64
	edgeHits   atomic.Int64
}

func newIdxEdgeProxy(origin http.Handler) *idxEdgeProxy {
	return &idxEdgeProxy{origin: origin, entries: make(map[string]idxEdgeEntry)}
}

func (p *idxEdgeProxy) do(req *http.Request) *httptest.ResponseRecorder {
	if req.Method == http.MethodGet {
		if entry, ok := p.entries[req.URL.RequestURI()]; ok {
			p.edgeHits.Add(1)
			rec := httptest.NewRecorder()
			rec.WriteHeader(entry.status)
			_, _ = rec.Write(entry.body)
			return rec
		}
	}

	p.originHits.Add(1)
	rec := httptest.NewRecorder()
	p.origin.ServeHTTP(rec, req)

	if req.Method == http.MethodGet && rec.Code == http.StatusOK {
		p.maybeStore(req.URL.RequestURI(), rec)
		return rec
	}
	if rec.Code >= 200 && rec.Code < 300 {
		p.evict(rec.Header().Get(httpcache.PurgeHeader))
	}
	return rec
}

func (p *idxEdgeProxy) maybeStore(uri string, rec *httptest.ResponseRecorder) {
	cdnCC := rec.Header().Get("CDN-Cache-Control")
	cc := rec.Header().Get("Cache-Control")
	if !strings.Contains(cdnCC, "max-age=") || strings.Contains(cc, "no-store") || strings.Contains(cc, "private") {
		return
	}
	p.entries[uri] = idxEdgeEntry{
		status: rec.Code,
		body:   append([]byte(nil), rec.Body.Bytes()...),
		tags:   splitCSVTags(rec.Header().Get(httpcache.TagHeader)),
	}
}

func (p *idxEdgeProxy) evict(raw string) {
	tags := splitCSVTags(raw)
	if len(tags) == 0 {
		return
	}
	purge := make(map[string]bool, len(tags))
	for _, t := range tags {
		purge[t] = true
	}
	for key, entry := range p.entries {
		for _, tag := range entry.tags {
			if purge[tag] {
				delete(p.entries, key)
				break
			}
		}
	}
}

func splitCSVTags(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}
