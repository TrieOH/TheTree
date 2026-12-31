package profiles_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
)

type orgHandleHTTPFixture struct {
	router  http.Handler
	tokens  map[string]string // by the names the tests use
	pubOrg  *models.Organization
	privOrg *models.Organization
}

func newOrgHandleHTTPFixture(t *testing.T) *orgHandleHTTPFixture {
	t.Helper()
	idx := api.New(t)
	owner, outsider := idx.Person("http-owner@trieoh.com"), idx.Person("http-outsider@trieoh.com")
	pubOrg := new(owner.Call(http.MethodPost, "/organizations", api.Object{"name": "public-co", "slug": "public-co", "visibility": "public"}).
		Read[models.Organization](http.StatusCreated))
	privOrg := idx.Org(owner, "private-co")
	idx.Project(owner, privOrg, "privproj")
	_, err := idx.DB.CreateProject(context.Background(), db.CreateProjectParams{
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

	return &orgHandleHTTPFixture{router: idx.Handler, tokens: map[string]string{"owner-tok": owner.Token, "outsider-tok": outsider.Token}, pubOrg: pubOrg, privOrg: privOrg}
}

func (f *orgHandleHTTPFixture) get(path, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+f.tokens[bearer])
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
