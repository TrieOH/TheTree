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

	spec "IdentityX"
	"IdentityX/internal/app/errmap"
	"IdentityX/internal/authz"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/platform_roles"
	"IdentityX/internal/features/profile_schemas"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/openapi"
	"IdentityX/internal/problems"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

type idxSQLCounter struct{ count atomic.Int64 }

func (c *idxSQLCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.count.Add(1)
	return ctx
}
func (c *idxSQLCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type noopLegalNotifier struct{}

func (noopLegalNotifier) NotifyPublished(context.Context, *models.Project, *models.LegalDocument) error {
	return nil
}

func setupIdentityXEdgeFixture(ctx context.Context, tb testing.TB, pool *pgxpool.Pool) (*idxEdgeProxy, uuid.UUID, uuid.UUID) {
	tb.Helper()
	q := sqlc.New(pool)
	orgsRepo := organizations.NewRepo(q)
	projectsRepo := projects.NewRepo(q)
	platformRolesRepo := platform_roles.NewRepo(q)
	schemasRepo := profile_schemas.NewRepo(q)
	legalRepo := legal_documents.NewRepo(q)
	az := authz.New(orgsRepo, projectsRepo, platformRolesRepo)

	ownerID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO actors (id, project_id, type, email, password_hash, verified_at)
		VALUES ($1, NULL, 'human', 'owner@perf.test', 'hash', NOW())
	`, ownerID)
	if err != nil {
		tb.Fatalf("seed actor: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO platform_roles (actor_id, role) VALUES ($1, 'admin')`, ownerID)
	if err != nil {
		tb.Fatalf("seed platform role: %v", err)
	}
	project, err := projectsRepo.Create(ctx, models.Project{
		OwnerID:     ownerID,
		Name:        "Perf Project",
		BrandSlug:   "perfproj",
		Domain:      new("perf.example.com"),
		DomainToken: new("tok"),
		Metadata:    json.RawMessage(`{}`),
	})
	if err != nil {
		tb.Fatalf("seed project: %v", err)
	}
	err = projectsRepo.AddMember(ctx, models.ProjectMember{
		ProjectID: project.ID,
		ActorID:   ownerID,
		Role:      models.ProjectRoleOwner,
		Metadata:  json.RawMessage(`{}`),
	})
	if err != nil {
		tb.Fatalf("seed project member: %v", err)
	}
	_, err = schemasRepo.Upsert(ctx, models.ProjectProfileSchema{
		ProjectID: nil,
		Schema:    json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"}}}`),
		Active:    true,
	})
	if err != nil {
		tb.Fatalf("seed platform schema: %v", err)
	}
	_, err = schemasRepo.Upsert(ctx, models.ProjectProfileSchema{
		ProjectID: &project.ID,
		Schema:    json.RawMessage(`{"type":"object","properties":{"bio":{"type":"string"}}}`),
		Active:    true,
	})
	if err != nil {
		tb.Fatalf("seed project schema: %v", err)
	}
	_, err = legalRepo.Publish(ctx, models.LegalDocument{
		ProjectID:   &project.ID,
		Kind:        models.LegalTerms,
		Version:     models.LegalVersion{Major: 1},
		Change:      models.LegalMajor,
		Summary:     "First version.",
		Content:     "Terms v1",
		ContentHash: "v1",
		EffectiveAt: time.Now().Add(30 * 24 * time.Hour),
	})
	if err != nil {
		tb.Fatalf("seed terms: %v", err)
	}

	srv := serverFrom(operations{
		profileSchemas: profile_schemas.New(profile_schemas.Deps{Schemas: schemasRepo, Projects: projectsRepo, Authz: az}),
		legalDocuments: legal_documents.New(legal_documents.Deps{Legal: legalRepo, Projects: projectsRepo, Authz: az, Notifier: noopLegalNotifier{}, Tx: database.NewPGXTxRunner(pool)}),
	})
	specOps, err := openapispec.Operations(spec.OpenAPISpec)
	if err != nil {
		tb.Fatalf("spec ops: %v", err)
	}
	chains, err := httpserver.Chains(specOps, testPrimitives())
	if err != nil {
		tb.Fatalf("chains: %v", err)
	}
	httpserver.UseProblems(problems.Mapper(errmap.Problem), "http://identityx.test")
	httpserver.UseOperationProblems(specOps, true)

	r := chi.NewRouter()
	r.Use(httpcache.Middleware)
	openapi.Mount(r, srv, chains)
	return newIdxEdgeProxy(r), ownerID, project.ID
}

func assertIdxPurgeEvicts(ctx context.Context, tb testing.TB, proxy *idxEdgeProxy, ownerID uuid.UUID, method, writePath, body, readPath, wantSubstr string) {
	tb.Helper()
	authCtx := models.WithIdentity(ctx, &models.Identity{
		Sub: models.Subject{ID: ownerID, Type: models.HumanActorType},
	})
	wreq := httptest.NewRequestWithContext(authCtx, method, writePath, strings.NewReader(body))
	wreq.Header.Set("Content-Type", "application/json")
	wrec := proxy.do(wreq)
	if wrec.Code < 200 || wrec.Code >= 300 {
		tb.Fatalf("%s %s status=%d body=%s", method, writePath, wrec.Code, wrec.Body.String())
	}
	if wrec.Header().Get(httpcache.PurgeHeader) == "" {
		tb.Fatalf("%s %s missing %s header", method, writePath, httpcache.PurgeHeader)
	}

	rreq := httptest.NewRequestWithContext(ctx, http.MethodGet, readPath, nil)
	rrec := proxy.do(rreq)
	if rrec.Code != http.StatusOK || !strings.Contains(rrec.Body.String(), wantSubstr) {
		tb.Fatalf("GET %s after purge: status=%d body=%s, want substring %q", readPath, rrec.Code, rrec.Body.String(), wantSubstr)
	}
}

func TestMeasureIdentityXEdgeCachePerf(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB edge cache perf test in -short mode")
	}

	basePool := testdb.Postgres(t, "../../db/migrations")
	sqlCounter := &idxSQLCounter{}
	cfg := basePool.Config().Copy()
	cfg.ConnConfig.Tracer = sqlCounter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	defer pool.Close()

	ctx := context.Background()
	proxy, ownerID, projectID := setupIdentityXEdgeFixture(ctx, t, pool)

	paths := []struct {
		name string
		path string
	}{
		{"getPlatformProfileSchema", "/profile-schema"},
		{"getProjectProfileSchema", "/projects/" + projectID.String() + "/profile-schema"},
		{"getProjectLegalDocument", "/projects/" + projectID.String() + "/legal-documents/terms"},
	}

	const n = 200
	var totalOrigin, totalEdge, totalSQL int64
	allDurs := make([]time.Duration, 0, n*len(paths))
	for _, ep := range paths {
		proxy.originHits.Store(0)
		proxy.edgeHits.Store(0)
		sqlCounter.count.Store(0)
		durs := make([]time.Duration, n)
		for i := range n {
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, ep.path, nil)
			t0 := time.Now()
			rec := proxy.do(req)
			durs[i] = time.Since(t0)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status=%d body=%s", ep.name, rec.Code, rec.Body.String())
			}
		}
		oHits := proxy.originHits.Load()
		eHits := proxy.edgeHits.Load()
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
		fmt.Printf("IDX_EDGE %s | n=%d | edge_hits=%d | origin_hits=%d | sql=%d | avg=%v | p50=%v\n",
			ep.name, n, eHits, oHits, sHits, sum/time.Duration(n), durs[n/2])
	}
	slices.Sort(allDurs)
	var sum time.Duration
	for _, d := range allDurs {
		sum += d
	}
	fmt.Printf("IDX_EDGE_TOTAL | reqs=%d | edge_hits=%d (%.1f%%) | origin_hits=%d | sql=%d | avg=%v | p50=%v\n",
		len(allDurs), totalEdge, 100*float64(totalEdge)/float64(len(allDurs)), totalOrigin, totalSQL, sum/time.Duration(len(allDurs)), allDurs[len(allDurs)/2])

	// Verify writes emit Cache-Purge-Tag and evict the cached edge entries.
	assertIdxPurgeEvicts(ctx, t, proxy, ownerID, http.MethodPut,
		"/profile-schema", `{"schema":{"type":"object","properties":{"v2_field":{"type":"string"}}},"active":true}`,
		"/profile-schema", "v2_field")
	assertIdxPurgeEvicts(ctx, t, proxy, ownerID, http.MethodPut,
		"/projects/"+projectID.String()+"/profile-schema", `{"schema":{"type":"object","properties":{"proj_v2":{"type":"string"}}},"active":true}`,
		"/projects/"+projectID.String()+"/profile-schema", "proj_v2")
	assertIdxPurgeEvicts(ctx, t, proxy, ownerID, http.MethodPost,
		"/projects/"+projectID.String()+"/legal-documents/terms/versions", `{"change":"major","summary":"New.","content":"Terms v2 updated"}`,
		"/projects/"+projectID.String()+"/legal-documents/terms", "Terms v2 updated")
}
