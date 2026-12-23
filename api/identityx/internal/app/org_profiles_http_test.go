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
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/platform_roles"
	"IdentityX/internal/features/profile_schemas"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/openapi"
	"IdentityX/internal/problems"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/go-chi/chi/v5"
)

type orgHandleHTTPFixture struct {
	router  chi.Router
	pubOrg  *models.Organization
	privOrg *models.Organization
}

func newOrgHandleHTTPFixture(t *testing.T) *orgHandleHTTPFixture {
	t.Helper()
	pool := testdb.Postgres(t, "../../db/migrations")
	ctx := context.Background()
	q := sqlc.New(pool)

	actorsRepo := actors.NewRepo(q)
	orgsRepo := organizations.NewRepo(q)
	projectsRepo := projects.NewRepo(q)
	platformRolesRepo := platform_roles.NewRepo(q)
	profilesRepo := profiles.NewRepo(q)
	schemasRepo := profile_schemas.NewRepo(q)
	authzSvc := authz.New(orgsRepo, projectsRepo, platformRolesRepo)

	ownerEmail := new("http-owner@trieoh.com")
	outsiderEmail := new("http-outsider@trieoh.com")
	owner, err := actorsRepo.Register(ctx, models.Actor{AuthMethod: models.PasswordAuthMethod, Email: ownerEmail, Type: models.HumanActorType})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	outsider, err := actorsRepo.Register(ctx, models.Actor{AuthMethod: models.PasswordAuthMethod, Email: outsiderEmail, Type: models.HumanActorType})
	if err != nil {
		t.Fatalf("register outsider: %v", err)
	}

	pubOrg, err := orgsRepo.Create(ctx, models.Organization{OwnerID: owner.ID, Name: "Public Co", Slug: "public-co", Visibility: models.ProfileVisibilityPublic})
	if err != nil {
		t.Fatalf("create pubOrg: %v", err)
	}
	_ = orgsRepo.AddMember(ctx, models.OrganizationMember{OrganizationID: pubOrg.ID, ActorID: owner.ID, Role: models.OrganizationRoleOwner})

	privOrg, err := orgsRepo.Create(ctx, models.Organization{OwnerID: owner.ID, Name: "Private Co", Slug: "private-co", Visibility: models.ProfileVisibilityPrivate})
	if err != nil {
		t.Fatalf("create privOrg: %v", err)
	}
	_ = orgsRepo.AddMember(ctx, models.OrganizationMember{OrganizationID: privOrg.ID, ActorID: owner.ID, Role: models.OrganizationRoleOwner})

	logo := new("https://cdn.example.com/p.png")
	domain := new("pub.example.com")
	domainToken := new("secret-token")
	_, err = projectsRepo.Create(ctx, models.Project{
		OrganizationID: &pubOrg.ID,
		OwnerID:        owner.ID,
		Name:           "Public Project",
		BrandSlug:      "pubproj",
		LogoURL:        logo,
		Domain:         domain,
		DomainToken:    domainToken,
		Metadata:       json.RawMessage(`{"internal":true}`),
	})
	if err != nil {
		t.Fatalf("create pub project: %v", err)
	}
	_, err = projectsRepo.Create(ctx, models.Project{
		OrganizationID: &privOrg.ID,
		OwnerID:        owner.ID,
		Name:           "Private Project",
		BrandSlug:      "privproj",
		Metadata:       json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("create priv project: %v", err)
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
	chains, err := httpserver.Chains(specOps, authPrimitives(auths, authzSvc))
	if err != nil {
		t.Fatalf("chains: %v", err)
	}
	err = attachOptionalAuth(chains, auths)
	if err != nil {
		t.Fatalf("attachOptionalAuth: %v", err)
	}

	r := chi.NewRouter()
	r.Use(httpcache.Middleware)
	openapi.Mount(r, serverFrom(operations{
		profiles: profiles.New(profiles.Deps{
			Profiles: profilesRepo,
			Schemas:  schemasRepo,
			Actors:   actorsRepo,
			Authz:    authzSvc,
		}),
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
