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
	"univents/internal/authz"
	"univents/internal/features/certifications"
	"univents/internal/features/editions"
	"univents/internal/features/events"
	"univents/internal/features/products"
	"univents/internal/features/programs"
	"univents/internal/features/registrations"
	"univents/internal/features/ticket_types"
	"univents/internal/openapi"
	"univents/internal/problems"
	"univents/internal/sqlc"
	"univents/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

type univentsSQLCounter struct{ count atomic.Int64 }

func (c *univentsSQLCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.count.Add(1)
	return ctx
}
func (c *univentsSQLCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type univentsEdgeFixture struct {
	proxy     *univentsEdgeProxy
	ownerID   uuid.UUID
	ev        *models.Event
	ed        *models.Edition
	tt        *models.TicketType
	prod      *models.Product
	variant   *models.ProductVariant
	prog      *models.Program
	occ       *models.ProgramOccurrence
	tpl       *models.CertificationTemplate
	cert      *models.Certification
	endpoints []struct{ name, path string }
}

func setupUniventsEdgeFixture(ctx context.Context, tb testing.TB, pool *pgxpool.Pool) *univentsEdgeFixture {
	tb.Helper()
	q := sqlc.New(pool)
	tx := database.NewPGXTxRunner(pool)
	eventsRepo := events.NewRepo(q)
	editionsRepo := editions.NewRepo(q)
	ticketTypesRepo := ticket_types.NewRepo(q)
	productsRepo := products.NewRepo(q)
	programsRepo := programs.NewRepo(q)
	registrationsRepo := registrations.NewRepo(q)
	certsRepo := certifications.NewRepo(q)
	az := authz.New(eventsRepo)

	fx := &univentsEdgeFixture{ownerID: uuid.New()}
	var err error
	fx.ev, err = eventsRepo.Create(ctx, &models.Event{FullName: "Perf Conf", Slug: "perf-conf", OwnerID: fx.ownerID, Status: models.EventStatusDraft})
	if err != nil {
		tb.Fatalf("seed event: %v", err)
	}
	_, err = eventsRepo.AddEventMember(ctx, fx.ev.ID, fx.ownerID, models.EventMemberRoleOwner)
	if err != nil {
		tb.Fatalf("seed event member: %v", err)
	}
	err = eventsRepo.Publish(ctx, fx.ev.ID)
	if err != nil {
		tb.Fatalf("publish event: %v", err)
	}
	fx.ed, err = editionsRepo.Create(ctx, &models.Edition{
		EventID: fx.ev.ID, Name: "2026", Slug: "2026", IsDraft: true,
		StartsAt: time.Now().Add(24 * time.Hour), EndsAt: time.Now().Add(72 * time.Hour), CreatedBy: fx.ownerID,
	})
	if err != nil {
		tb.Fatalf("seed edition: %v", err)
	}
	err = editionsRepo.Publish(ctx, fx.ed.ID)
	if err != nil {
		tb.Fatalf("publish edition: %v", err)
	}
	fx.tt, err = ticketTypesRepo.Create(ctx, &models.TicketType{EditionID: fx.ed.ID, Name: "GA", PriceCents: 10000})
	if err != nil {
		tb.Fatalf("seed ticket type: %v", err)
	}
	fx.prod, err = productsRepo.CreateProduct(ctx, &models.Product{EditionID: fx.ed.ID, VendorCode: "TEE-2026"})
	if err != nil {
		tb.Fatalf("seed product: %v", err)
	}
	fx.variant, err = productsRepo.CreateVariant(ctx, &models.ProductVariant{
		EditionID: fx.ed.ID, ProductID: fx.prod.ID, VendorCode: "TEE-2026-M", Name: "Tee M", Price: 5000,
	})
	if err != nil {
		tb.Fatalf("seed variant: %v", err)
	}
	fx.prog, err = programsRepo.Create(ctx, &models.Program{EditionID: fx.ed.ID, Kind: models.ProgramKindActivity, Name: "Keynote"})
	if err != nil {
		tb.Fatalf("seed program: %v", err)
	}
	fx.occ, err = programsRepo.CreateOccurrence(ctx, &models.ProgramOccurrence{
		EditionID: fx.ed.ID, ProgramID: fx.prog.ID,
		StartsAt: time.Now().Add(25 * time.Hour), EndsAt: time.Now().Add(26 * time.Hour),
	})
	if err != nil {
		tb.Fatalf("seed occurrence: %v", err)
	}
	fx.tpl, err = certsRepo.CreateTemplate(ctx, models.CreateCertificationTemplateInput{
		EditionID: fx.ed.ID, Kind: models.CertificationTemplateKindProgramAttendance,
		Name: "Attendance Cert", DesignData: json.RawMessage(`{"bg":"#fff"}`),
	})
	if err != nil {
		tb.Fatalf("seed cert template: %v", err)
	}
	err = certsRepo.LinkCertTemplate(ctx, fx.tpl.ID, fx.prog.ID)
	if err != nil {
		tb.Fatalf("link cert template: %v", err)
	}
	reg, err := registrationsRepo.Create(ctx, &models.Registration{
		EditionID: fx.ed.ID, TicketTypeID: fx.tt.ID, PurchaserID: fx.ownerID,
		AttendeeUserID: &fx.ownerID, AttendeeEmail: "ada@perf.test", AttendeeName: "Ada Lovelace",
		Status: models.RegistrationStatusConfirmed,
	})
	if err != nil {
		tb.Fatalf("seed registration: %v", err)
	}
	fx.cert, err = certsRepo.Certify(ctx, models.CertifyInput{
		EditionID: fx.ed.ID, RegistrationID: reg.ID, UserID: fx.ownerID,
		TemplateID: &fx.tpl.ID, ProgramID: &fx.prog.ID, VerificationHash: "verify-perf-hash-001",
	})
	if err != nil {
		tb.Fatalf("seed cert: %v", err)
	}

	srv := newServer(
		nil,
		certifications.NewHandlers(certifications.New(certifications.Deps{
			Events: eventsRepo, Editions: editionsRepo, Certs: certsRepo, Programs: programsRepo, Authz: az,
		})),
		nil,
		editions.NewHandlers(editions.New(editions.Deps{Events: eventsRepo, Editions: editionsRepo, Authz: az})),
		events.NewHandlers(events.New(events.Deps{Events: eventsRepo, Authz: az, Tx: tx})),
		nil,
		products.NewHandlers(products.New(products.Deps{
			Events: eventsRepo, Editions: editionsRepo, Products: productsRepo, Authz: az, Tx: tx,
		})),
		programs.NewHandlers(programs.New(programs.Deps{
			Events: eventsRepo, Editions: editionsRepo, Programs: programsRepo, Occurrences: programsRepo,
			TicketTypes: ticketTypesRepo, Participations: programsRepo, Authz: az, Tx: tx,
		})),
		nil, nil, nil,
		ticket_types.NewHandlers(ticket_types.New(ticket_types.Deps{
			Events: eventsRepo, Editions: editionsRepo, TicketTypes: ticketTypesRepo, Authz: az,
		})),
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
		{"getProduct", "/products/" + fx.prod.ID.String()},
		{"getProductByVendorCode", "/editions/" + fx.ed.ID.String() + "/products/" + fx.prod.VendorCode + ":by-code"},
		{"listProductVariants", "/products/" + fx.prod.ID.String() + "/variants"},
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

	basePool := testdb.Postgres(t, "../../db/migrations")
	sqlCounter := &univentsSQLCounter{}
	cfg := basePool.Config().Copy()
	cfg.ConnConfig.Tracer = sqlCounter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	defer pool.Close()

	ctx := context.Background()
	fx := setupUniventsEdgeFixture(ctx, t, pool)

	const n = 200
	var totalOrigin, totalEdge, totalSQL int64
	allDurs := make([]time.Duration, 0, n*len(fx.endpoints))
	for _, ep := range fx.endpoints {
		fx.proxy.originHits.Store(0)
		fx.proxy.edgeHits.Store(0)
		sqlCounter.count.Store(0)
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
		sHits := sqlCounter.count.Load()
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
		fmt.Sprintf(`{"name":"Edition 2026 Renamed","slug":"2026","starts_at":%q,"ends_at":%q}`, starts, ends),
		"/events/"+fx.ev.Slug+":by-slug/editions/"+fx.ed.Slug+":by-slug", "Edition 2026 Renamed")
	assertUniventsPurgeEvicts(ctx, t, fx, http.MethodPatch,
		"/ticket-types/"+fx.tt.ID.String(),
		`{"name":"GA Updated","access_level":0,"price_cents":12000}`,
		"/ticket-types/"+fx.tt.ID.String(), "GA Updated")
	assertUniventsPurgeEvicts(ctx, t, fx, http.MethodPatch,
		"/variants/"+fx.variant.ID.String(),
		`{"vendor_code":"TEE-2026-M","name":"Tee M Updated","price":5500}`,
		"/products/"+fx.prod.ID.String()+"/variants", "Tee M Updated")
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
