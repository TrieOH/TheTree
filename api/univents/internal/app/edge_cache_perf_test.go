package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	spec "univents"
	"univents/internal/features/certifications"
	"univents/internal/features/editions"
	"univents/internal/features/events"
	"univents/internal/features/products"
	"univents/internal/features/programs"
	"univents/internal/features/ticket_types"
	"univents/internal/openapi"
	"univents/internal/problems"
	"univents/internal/sqlc"
	"univents/internal/testseed"
	"univents/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/go-chi/chi/v5"
)

type univentsEdgeEntry struct {
	status int
	body   []byte
	tags   []string
}

type univentsEdgeProxy struct {
	origin     http.Handler
	entries    map[string]univentsEdgeEntry
	originHits atomic.Int64
	edgeHits   atomic.Int64
}

func newUniventsEdgeProxy(origin http.Handler) *univentsEdgeProxy {
	return &univentsEdgeProxy{origin: origin, entries: make(map[string]univentsEdgeEntry)}
}

func (p *univentsEdgeProxy) do(req *http.Request) *httptest.ResponseRecorder {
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

func (p *univentsEdgeProxy) maybeStore(uri string, rec *httptest.ResponseRecorder) {
	cdnCC := rec.Header().Get("CDN-Cache-Control")
	cc := rec.Header().Get("Cache-Control")
	if !strings.Contains(cdnCC, "max-age=") || strings.Contains(cc, "no-store") || strings.Contains(cc, "private") {
		return
	}
	p.entries[uri] = univentsEdgeEntry{
		status: rec.Code,
		body:   append([]byte(nil), rec.Body.Bytes()...),
		tags:   splitUniventsTags(rec.Header().Get(httpcache.TagHeader)),
	}
}

func (p *univentsEdgeProxy) evict(raw string) {
	tags := splitUniventsTags(raw)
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

func splitUniventsTags(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

type univentsEdgeFixture struct {
	proxy     *univentsEdgeProxy
	ownerID   uuid.UUID
	ev        *models.Event
	ed        *models.Edition
	tt        *models.TicketType
	variant   *models.ProductVariant
	prog      *models.Program
	occ       *models.ProgramOccurrence
	tpl       *models.CertificationTemplate
	cert      *models.Certification
	endpoints []struct{ name, path string }
}

func setupUniventsEdgeFixture(ctx context.Context, tb testing.TB, w *testseed.World) *univentsEdgeFixture {
	tb.Helper()
	fx := &univentsEdgeFixture{ev: w.Event()}
	fx.ownerID = fx.ev.OwnerID
	fx.ed = w.Edition(fx.ev)
	fx.tt = w.Ticket(fx.ed, 10000, nil)
	fx.variant = w.Variant(fx.ed, 5000, nil)
	fx.prog = w.Program(fx.ed, models.ProgramKindActivity)
	fx.occ = w.Occurrence(fx.prog, nil)
	reg := w.Registration(fx.tt, fx.ownerID, models.RegistrationStatusConfirmed)

	db := w.DB
	prod, err := db.GetProductByID(ctx, fx.variant.ProductID)
	if err != nil {
		tb.Fatalf("get product: %v", err)
	}
	fx.tpl, err = db.CreateCertificationTemplate(ctx, sqlc.CreateCertificationTemplateParams{
		EditionID:  fx.ed.ID,
		Kind:       models.CertificationTemplateKindProgramAttendance,
		Name:       "Attendance Cert",
		DesignData: json.RawMessage(`{"bg":"#fff"}`),
	})
	if err != nil {
		tb.Fatalf("seed cert template: %v", err)
	}
	err = db.CreateCertificationTemplateProgram(ctx, sqlc.CreateCertificationTemplateProgramParams{TemplateID: fx.tpl.ID, ProgramID: fx.prog.ID})
	if err != nil {
		tb.Fatalf("link cert template: %v", err)
	}
	fx.cert, err = db.CreateCertification(ctx, sqlc.CreateCertificationParams{
		EditionID:        fx.ed.ID,
		TemplateID:       &fx.tpl.ID,
		RegistrationID:   reg.ID,
		UserID:           fx.ownerID,
		ProgramID:        &fx.prog.ID,
		VerificationHash: "verify-perf-hash-001",
	})
	if err != nil {
		tb.Fatalf("seed cert: %v", err)
	}

	srv := newServer(
		nil,
		certifications.NewHandlers(certifications.New(certifications.Deps{DB: db, Authz: w.Authz})),
		nil,
		editions.NewHandlers(editions.New(editions.Deps{DB: db, Authz: w.Authz})),
		events.NewHandlers(events.New(events.Deps{DB: db, Authz: w.Authz, Tx: w.Tx})),
		nil,
		products.NewHandlers(products.New(products.Deps{DB: db, Authz: w.Authz, Tx: w.Tx})),
		programs.NewHandlers(programs.New(programs.Deps{DB: db, Authz: w.Authz, Tx: w.Tx})),
		nil, nil, nil,
		ticket_types.NewHandlers(ticket_types.New(ticket_types.Deps{DB: db, Authz: w.Authz})),
		nil, nil,
	)

	specOps, err := openapispec.Operations(spec.OpenAPISpec)
	if err != nil {
		tb.Fatalf("spec ops: %v", err)
	}
	passThrough := func(next http.Handler) http.Handler { return next }
	chains, err := httpserver.Chains(specOps, httpserver.Primitives{JWT: passThrough, APIKey: passThrough, Any: passThrough})
	if err != nil {
		tb.Fatalf("chains: %v", err)
	}
	httpserver.UseProblems(problems.Mapper(nil), "http://univents.test")
	httpserver.UseOperationProblems(specOps, true)

	r := chi.NewRouter()
	r.Use(httpcache.Middleware)
	openapi.Mount(r, srv, chains)
	fx.proxy = newUniventsEdgeProxy(r)
	fx.endpoints = []struct{ name, path string }{
		{"getEditionBySlug", "/events/" + fx.ev.Slug + ":by-slug/editions/" + fx.ed.Slug + ":by-slug"},
		{"getProduct", "/products/" + prod.ID.String()},
		{"getProductByVendorCode", "/editions/" + fx.ed.ID.String() + "/products/" + prod.VendorCode + ":by-code"},
		{"listProductVariants", "/products/" + prod.ID.String() + "/variants"},
		{"getVariantByVendorCode", "/editions/" + fx.ed.ID.String() + "/variants/" + fx.variant.VendorCode + ":by-code"},
		{"getProgram", "/programs/" + fx.prog.ID.String()},
		{"listProgramOccurrences", "/programs/" + fx.prog.ID.String() + "/occurrences"},
		{"getOccurrence", "/occurrences/" + fx.occ.ID.String()},
		{"getTicketType", "/ticket-types/" + fx.tt.ID.String()},
		{"listCertificationTemplates", "/editions/" + fx.ed.ID.String() + "/certifications/templates"},
		{"getCertificationTemplate", "/certifications/templates/" + fx.tpl.ID.String()},
		{"listCertificationTemplateLinks", "/certifications/templates/" + fx.tpl.ID.String() + "/links"},
		{"verifyCertification", "/verify/" + fx.cert.VerificationHash},
	}
	return fx
}

func assertUniventsPurgeEvicts(ctx context.Context, tb testing.TB, fx *univentsEdgeFixture, method, writePath, body, readPath, wantSubstr string) {
	tb.Helper()
	authCtx := idx.WithIdentity(ctx, &idx.Identity{Sub: idx.Subject{ID: fx.ownerID, Type: idx.HumanActorType}})
	wreq := httptest.NewRequestWithContext(authCtx, method, writePath, strings.NewReader(body))
	wreq.Header.Set("Content-Type", "application/json")
	wrec := fx.proxy.do(wreq)
	if wrec.Code < 200 || wrec.Code >= 300 {
		tb.Fatalf("%s %s status=%d body=%s", method, writePath, wrec.Code, wrec.Body.String())
	}
	if wrec.Header().Get(httpcache.PurgeHeader) == "" {
		tb.Fatalf("%s %s missing %s header", method, writePath, httpcache.PurgeHeader)
	}
	rreq := httptest.NewRequestWithContext(ctx, http.MethodGet, readPath, nil)
	rrec := fx.proxy.do(rreq)
	if rrec.Code != http.StatusOK || !strings.Contains(rrec.Body.String(), wantSubstr) {
		tb.Fatalf("GET %s after purge: status=%d body=%s, want %q", readPath, rrec.Code, rrec.Body.String(), wantSubstr)
	}
}

func TestMeasureUniventsEdgeCachePerf(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB edge cache perf test in -short mode")
	}

	var queries atomic.Int64
	ctx := context.Background()
	fx := setupUniventsEdgeFixture(ctx, t, testseed.New(t).Hook(func(string) error {
		queries.Add(1)
		return nil
	}))

	const n = 200
	var totalOrigin, totalEdge, totalSQL int64
	allDurs := make([]time.Duration, 0, n*len(fx.endpoints))
	for _, ep := range fx.endpoints {
		fx.proxy.originHits.Store(0)
		fx.proxy.edgeHits.Store(0)
		queries.Store(0)
		durs := make([]time.Duration, n)
		for i := range n {
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, ep.path, nil)
			t0 := time.Now()
			rec := fx.proxy.do(req)
			durs[i] = time.Since(t0)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status=%d body=%s", ep.name, rec.Code, rec.Body.String())
			}
		}
		oHits := fx.proxy.originHits.Load()
		eHits := fx.proxy.edgeHits.Load()
		sHits := queries.Load()
		if oHits != 1 || eHits != n-1 {
			t.Fatalf("%s expected 1 origin hit and %d edge hits, got origin=%d edge=%d", ep.name, n-1, oHits, eHits)
		}
		totalOrigin += oHits
		totalEdge += eHits
		totalSQL += sHits
		allDurs = append(allDurs, durs...)
		slices.Sort(durs)
		var sum time.Duration
		for _, d := range durs {
			sum += d
		}
		fmt.Printf("UNIVENTS_EDGE %s | n=%d | edge_hits=%d | origin_hits=%d | sql=%d | avg=%v | p50=%v\n",
			ep.name, n, eHits, oHits, sHits, sum/time.Duration(n), durs[n/2])
	}
	slices.Sort(allDurs)
	var sum time.Duration
	for _, d := range allDurs {
		sum += d
	}
	fmt.Printf("UNIVENTS_EDGE_TOTAL | reqs=%d | edge_hits=%d (%.1f%%) | origin_hits=%d | sql=%d | avg=%v | p50=%v\n",
		len(allDurs), totalEdge, 100*float64(totalEdge)/float64(len(allDurs)), totalOrigin, totalSQL, sum/time.Duration(len(allDurs)), allDurs[len(allDurs)/2])

	// Verify writes emit Cache-Purge-Tag and evict every affected cached read.
	starts := fx.ed.StartsAt.UTC().Format(time.RFC3339)
	ends := fx.ed.EndsAt.UTC().Format(time.RFC3339)
	assertUniventsPurgeEvicts(ctx, t, fx, http.MethodPatch,
		"/editions/"+fx.ed.ID.String(),
		fmt.Sprintf(`{"name":"Edition 2026 Renamed","slug":%q,"starts_at":%q,"ends_at":%q}`, fx.ed.Slug, starts, ends),
		"/events/"+fx.ev.Slug+":by-slug/editions/"+fx.ed.Slug+":by-slug", "Edition 2026 Renamed")
	assertUniventsPurgeEvicts(ctx, t, fx, http.MethodPatch,
		"/ticket-types/"+fx.tt.ID.String(),
		`{"name":"GA Updated","access_level":0,"price_cents":12000}`,
		"/ticket-types/"+fx.tt.ID.String(), "GA Updated")
	assertUniventsPurgeEvicts(ctx, t, fx, http.MethodPatch,
		"/variants/"+fx.variant.ID.String(),
		`{"vendor_code":"TEE","name":"Tee M Updated","price":5500}`,
		"/products/"+fx.variant.ProductID.String()+"/variants", "Tee M Updated")
	assertUniventsPurgeEvicts(ctx, t, fx, http.MethodPatch,
		"/programs/"+fx.prog.ID.String(),
		`{"kind":"activity","name":"Keynote Updated","min_access_level":0}`,
		"/programs/"+fx.prog.ID.String(), "Keynote Updated")
	assertUniventsPurgeEvicts(ctx, t, fx, http.MethodPut,
		"/certifications/templates/"+fx.tpl.ID.String(),
		`{"kind":"program_attendance","name":"Cert Updated","design_data":{"bg":"#000"}}`,
		"/certifications/templates/"+fx.tpl.ID.String(), "Cert Updated")
	assertUniventsPurgeEvicts(ctx, t, fx, http.MethodPost,
		"/certifications/"+fx.cert.ID.String()+"/invalidate",
		`{"reason":"revoked in test"}`,
		"/verify/"+fx.cert.VerificationHash, `"valid":false`)
}
