package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	spec "IdentityX"
	"IdentityX/internal/app/errmap"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/openapi"
	"IdentityX/internal/problems"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/go-chi/chi/v5"
)

type orgHandleHTTPFixture struct {
	router  chi.Router
	pubOrg  *models.Organization
	privOrg *models.Organization
}

func newOrgHandleHTTPFixture(t *testing.T) *orgHandleHTTPFixture {
	t.Helper()
	w := testseed.New(t)
	owner, outsider := w.Actor("http-owner@trieoh.com"), w.Actor("http-outsider@trieoh.com")
	pubOrg, privOrg := w.Org(owner, "public-co"), w.Org(owner, "private-co")
	w.Exec(`UPDATE profiles SET visibility = 'private' WHERE organization_id = $1`, privOrg.ID)
	w.Project(owner, privOrg, "privproj")
	_, err := w.DB.CreateProject(context.Background(), sqlc.CreateProjectParams{
		OrganizationID: &pubOrg.ID,
		OwnerID:        new(owner.ID),
		Name:           "Public Project",
		LogoUrl:        new("https://cdn.example.com/p.png"),
		Domain:         new("pub.example.com"),
		DomainToken:    new("secret-token"),
		BrandSlug:      "pubproj",
		Metadata:       json.RawMessage(`{"internal":true}`),
	})
	if err != nil {
		t.Fatalf("create pub project: %v", err)
	}

	specOps, err := openapispec.Operations(spec.OpenAPISpec)
	if err != nil {
		t.Fatalf("parse spec: %v", err)
	}
	httpserver.UseProblems(problems.Mapper(errmap.Problem), "https://api.identityx.trieoh.com/problems")
	httpserver.UseOperationProblems(specOps, false)

	tokens := map[string]uuid.UUID{
		"owner-tok":    owner.ID,
		"outsider-tok": outsider.ID,
	}
	auths := httpserver.Authenticators{
		JWT: func(ctx context.Context, tok string) (context.Context, error) {
			id, ok := tokens[tok]
			if !ok {
				return nil, httpserver.ErrMissingBearer
			}
			return models.WithIdentity(ctx, &models.Identity{
				Sub: models.Subject{ID: id, Type: models.HumanActorType},
			}), nil
		},
		APIKey: func(_ context.Context, _ string) (context.Context, error) {
			return nil, httpserver.ErrMissingAPIKey
		},
	}
	chains, err := httpserver.Chains(specOps, authPrimitives(auths, w.Authz))
	if err != nil {
		t.Fatalf("chains: %v", err)
	}
	err = httpserver.AddGuards(chains, guards(completedSetup(), w.DB, nil, auths)...)
	if err != nil {
		t.Fatalf("guards: %v", err)
	}

	r := chi.NewRouter()
	r.Use(httpcache.Middleware)
	openapi.Mount(r, serverFrom(operations{
		profiles: profiles.New(profiles.Deps{DB: w.DB, Schemas: profileschemas.NewStore(w.DB), Authz: w.Authz}),
	}), chains)
	return &orgHandleHTTPFixture{router: r, pubOrg: pubOrg, privOrg: privOrg}
}

func (f *orgHandleHTTPFixture) get(path, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func TestOrgHandleEdgeCachingAndPrivateNoStoreHTTP(t *testing.T) {
	f := newOrgHandleHTTPFixture(t)

	t.Run("public org by-handle is edge cached", func(t *testing.T) {
		rec := f.get("/profiles/by-handle/public-co", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("want 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Header().Get("CDN-Cache-Control"), "max-age=") {
			t.Fatalf("missing CDN-Cache-Control: %q", rec.Header().Get("CDN-Cache-Control"))
		}
		if !strings.Contains(rec.Header().Get(httpcache.TagHeader), cachetags.Org(f.pubOrg.ID)) {
			t.Fatalf("missing org cache tag: %q", rec.Header().Get(httpcache.TagHeader))
		}
	})

	t.Run("private org by-handle is 404 for non-members and no-store for members", func(t *testing.T) {
		if rec := f.get("/profiles/by-handle/private-co", ""); rec.Code != http.StatusNotFound {
			t.Fatalf("anon want 404, got %d", rec.Code)
		}
		if rec := f.get("/profiles/by-handle/private-co", "outsider-tok"); rec.Code != http.StatusNotFound {
			t.Fatalf("outsider want 404, got %d", rec.Code)
		}
		rec := f.get("/profiles/by-handle/private-co", "owner-tok")
		if rec.Code != http.StatusOK {
			t.Fatalf("member want 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") || rec.Header().Get("CDN-Cache-Control") != "" {
			t.Fatalf("member view must be no-store and not CDN-cached: cc=%q cdn=%q",
				rec.Header().Get("Cache-Control"), rec.Header().Get("CDN-Cache-Control"))
		}
	})

	t.Run("public org projects returns strict public DTO and is edge cached", func(t *testing.T) {
		rec := f.get("/profiles/by-handle/public-co/projects", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("want 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Header().Get("CDN-Cache-Control"), "max-age=") {
			t.Fatalf("missing CDN-Cache-Control: %q", rec.Header().Get("CDN-Cache-Control"))
		}
		var projResp struct {
			Items []map[string]any `json:"items"`
		}
		err := json.Unmarshal(rec.Body.Bytes(), &projResp)
		if err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(projResp.Items) != 1 {
			t.Fatalf("want 1 project, got %d", len(projResp.Items))
		}
		for _, forbidden := range []string{"metadata", "domain_token", "owner_id"} {
			if _, exists := projResp.Items[0][forbidden]; exists {
				t.Fatalf("public project DTO leaked %q: %v", forbidden, projResp.Items[0])
			}
		}
	})

	t.Run("private org projects is no-store for member", func(t *testing.T) {
		rec := f.get("/profiles/by-handle/private-co/projects", "owner-tok")
		if rec.Code != http.StatusOK {
			t.Fatalf("want 200, got %d", rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") || rec.Header().Get("CDN-Cache-Control") != "" {
			t.Fatalf("member view must be no-store and not CDN-cached: cc=%q cdn=%q",
				rec.Header().Get("Cache-Control"), rec.Header().Get("CDN-Cache-Control"))
		}
	})
}
