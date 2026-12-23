package app

import (
	"bytes"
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

type actorProfileHTTPFixture struct {
	router      chi.Router
	proxy       *idxEdgeProxy
	platPriv    *models.Actor
	platPub     *models.Actor
	orgPeer     *models.Actor
	projPeer    *models.Actor
	outsider    *models.Actor
	proj        *models.Project
	projPriv    *models.Actor
	projPub     *models.Actor
	projOther   *models.Actor
	projService *models.Actor
}

func seedProfileHTTPActors(t *testing.T, q *sqlc.Queries) (*actorProfileHTTPFixture, *profiles.Operations, *authz.Service) {
	t.Helper()
	ctx := context.Background()

	actorsRepo := actors.NewRepo(q)
	orgsRepo := organizations.NewRepo(q)
	projectsRepo := projects.NewRepo(q)
	platformRolesRepo := platform_roles.NewRepo(q)
	profilesRepo := profiles.NewRepo(q)
	schemasRepo := profile_schemas.NewRepo(q)
	authzSvc := authz.New(orgsRepo, projectsRepo, platformRolesRepo)

	regPlat := func(email string) *models.Actor {
		a, err := actorsRepo.Register(ctx, models.Actor{
			AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType,
		})
		if err != nil {
			t.Fatalf("register %s: %v", email, err)
		}
		return a
	}
	regProj := func(projectID uuid.UUID, typ models.ActorType, email *string) *models.Actor {
		method := models.PasswordAuthMethod
		if typ == models.ServiceActorType {
			method = models.APIKeyAuthMethod
		}
		a, err := actorsRepo.Register(ctx, models.Actor{
			ProjectID: &projectID, AuthMethod: method, Email: email, Type: typ,
		})
		if err != nil {
			t.Fatalf("register project actor: %v", err)
		}
		return a
	}

	f := &actorProfileHTTPFixture{
		platPriv: regPlat("priv-plat@trieoh.com"),
		platPub:  regPlat("pub-plat@trieoh.com"),
		orgPeer:  regPlat("org-peer@trieoh.com"),
		projPeer: regPlat("proj-peer@trieoh.com"),
		outsider: regPlat("outsider-plat@trieoh.com"),
	}

	org, err := orgsRepo.Create(ctx, models.Organization{
		OwnerID: f.platPriv.ID, Name: "HTTP Org", Slug: "http-org", Visibility: models.ProfileVisibilityPrivate,
	})
	if err != nil {
		t.Fatalf("create org: %v", err)
	}
	_ = orgsRepo.AddMember(ctx, models.OrganizationMember{OrganizationID: org.ID, ActorID: f.platPriv.ID, Role: models.OrganizationRoleOwner})
	_ = orgsRepo.AddMember(ctx, models.OrganizationMember{OrganizationID: org.ID, ActorID: f.orgPeer.ID, Role: models.OrganizationRoleMember})

	proj, err := projectsRepo.Create(ctx, models.Project{
		OrganizationID: &org.ID, OwnerID: f.platPriv.ID, Name: "HTTP Proj", BrandSlug: "httpproj", Metadata: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	f.proj = proj
	_ = projectsRepo.AddMember(ctx, models.ProjectMember{ProjectID: proj.ID, ActorID: f.projPeer.ID, Role: models.ProjectRoleMember, Metadata: json.RawMessage(`{}`)})

	e1, e2, e3 := new("p1@app.com"), new("p2@app.com"), new("p3@app.com")
	f.projPriv = regProj(proj.ID, models.HumanActorType, e1)
	f.projPub = regProj(proj.ID, models.HumanActorType, e2)
	f.projOther = regProj(proj.ID, models.HumanActorType, e3)
	f.projService = regProj(proj.ID, models.ServiceActorType, nil)

	seeds := []struct {
		id     uuid.UUID
		handle string
		vis    models.ProfileVisibility
		bio    string
	}{
		{f.platPriv.ID, "http-plat-priv", models.ProfileVisibilityPrivate, `{"bio":"secret"}`},
		{f.platPub.ID, "http-plat-pub", models.ProfileVisibilityPublic, `{"bio":"open"}`},
		{f.projPriv.ID, "http-proj-priv", models.ProfileVisibilityPrivate, `{"bio":"proj-secret"}`},
		{f.projPub.ID, "http-proj-pub", models.ProfileVisibilityPublic, `{"bio":"proj-open"}`},
	}
	for _, s := range seeds {
		h := new(s.handle)
		_, err = profilesRepo.Upsert(ctx, models.ActorProfile{
			ActorID: s.id, Handle: h, Visibility: s.vis, Profile: json.RawMessage(s.bio), SchemaVersion: 1,
		})
		if err != nil {
			t.Fatalf("seed profile %s: %v", s.handle, err)
		}
	}

	ops := profiles.New(profiles.Deps{
		Profiles: profilesRepo, Schemas: schemasRepo, Actors: actorsRepo, Authz: authzSvc,
	})
	return f, ops, authzSvc
}

func newActorProfileHTTPFixture(t *testing.T) *actorProfileHTTPFixture {
	t.Helper()
	pool := testdb.Postgres(t, "../../db/migrations")
	f, profOps, authzSvc := seedProfileHTTPActors(t, sqlc.New(pool))

	specOps, err := openapispec.Operations(spec.OpenAPISpec)
	if err != nil {
		t.Fatalf("parse spec: %v", err)
	}
	httpserver.UseProblems(problems.Mapper(errmap.Problem), "https://api.identityx.trieoh.com/problems")
	httpserver.UseOperationProblems(specOps, false)

	jwtUsers := map[string]models.Subject{
		"plat-priv-jwt":  {ID: f.platPriv.ID, Type: models.HumanActorType},
		"plat-pub-jwt":   {ID: f.platPub.ID, Type: models.HumanActorType},
		"org-peer-jwt":   {ID: f.orgPeer.ID, Type: models.HumanActorType},
		"proj-peer-jwt":  {ID: f.projPeer.ID, Type: models.HumanActorType},
		"outsider-jwt":   {ID: f.outsider.ID, Type: models.HumanActorType},
		"proj-priv-jwt":  {ID: f.projPriv.ID, ProjectID: &f.proj.ID, Type: models.HumanActorType},
		"proj-other-jwt": {ID: f.projOther.ID, ProjectID: &f.proj.ID, Type: models.HumanActorType},
	}
	apiKeyUsers := map[string]models.Subject{
		"svc-key-fixture": {ID: f.projService.ID, ProjectID: &f.proj.ID, Type: models.ServiceActorType},
	}
	auths := httpserver.Authenticators{
		JWT: func(ctx context.Context, tok string) (context.Context, error) {
			sub, ok := jwtUsers[tok]
			if !ok {
				return nil, httpserver.ErrMissingBearer
			}
			return models.WithIdentity(ctx, &models.Identity{Sub: sub}), nil
		},
		APIKey: func(ctx context.Context, key string) (context.Context, error) {
			sub, ok := apiKeyUsers[key]
			if !ok {
				return nil, httpserver.ErrMissingAPIKey
			}
			return models.WithIdentity(ctx, &models.Identity{
				Sub:  sub,
				Cred: models.Credential{Type: models.APIKeyCredentialType},
			}), nil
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
	openapi.Mount(r, serverFrom(operations{profiles: profOps}), chains)
	f.router = r
	f.proxy = newIdxEdgeProxy(r)
	return f
}

func (f *actorProfileHTTPFixture) do(method, path, bearer, apiKey, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader([]byte(body)))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func assertNoStoreResponse(t *testing.T, label string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%s want 200, got %d (%s)", label, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") || rec.Header().Get("CDN-Cache-Control") != "" {
		t.Fatalf("%s must be no-store and not CDN-cached: cc=%q cdn=%q",
			label, rec.Header().Get("Cache-Control"), rec.Header().Get("CDN-Cache-Control"))
	}
}

func TestPrivateActorProfilesHTTPAndEdgeCaching(t *testing.T) {
	f := newActorProfileHTTPFixture(t)
	t.Run("public platform profile is edge cached", f.testPublicPlatformCached)
	t.Run("private platform profile 404 for anon/outsider and no-store for self/peers", f.testPrivatePlatformHTTP)
	t.Run("private project profile 404 for anon/other and no-store for authorized callers", f.testPrivateProjectHTTP)
	t.Run("toggling public platform profile to private purges edge cache", f.testTogglePurgesEdgeCache)
	t.Run("batch project profiles over HTTP respects X-API-Key service actor", f.testBatchProjectHTTP)
	t.Run("batch platform profiles over HTTP filters private and project actors", f.testBatchPlatformHTTP)
}

func (f *actorProfileHTTPFixture) testPublicPlatformCached(t *testing.T) {
	for _, path := range []string{"/actors/" + f.platPub.ID.String() + "/profile", "/profiles/by-handle/http-plat-pub"} {
		rec := f.do(http.MethodGet, path, "", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s want 200, got %d (%s)", path, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Header().Get("CDN-Cache-Control"), "max-age=") {
			t.Fatalf("GET %s missing CDN-Cache-Control: %q", path, rec.Header().Get("CDN-Cache-Control"))
		}
		if !strings.Contains(rec.Header().Get(httpcache.TagHeader), cachetags.Profile(f.platPub.ID)) {
			t.Fatalf("GET %s missing profile cache tag: %q", path, rec.Header().Get(httpcache.TagHeader))
		}
	}
}

func (f *actorProfileHTTPFixture) testPrivatePlatformHTTP(t *testing.T) {
	for _, path := range []string{"/actors/" + f.platPriv.ID.String() + "/profile", "/profiles/by-handle/http-plat-priv"} {
		if rec := f.do(http.MethodGet, path, "", "", ""); rec.Code != http.StatusNotFound {
			t.Fatalf("anon GET %s want 404, got %d", path, rec.Code)
		}
		if rec := f.do(http.MethodGet, path, "outsider-jwt", "", ""); rec.Code != http.StatusNotFound {
			t.Fatalf("outsider GET %s want 404, got %d", path, rec.Code)
		}
		for _, tok := range []string{"plat-priv-jwt", "org-peer-jwt", "proj-peer-jwt"} {
			assertNoStoreResponse(t, tok+" GET "+path, f.do(http.MethodGet, path, tok, "", ""))
		}
	}
}

func (f *actorProfileHTTPFixture) testPrivateProjectHTTP(t *testing.T) {
	paths := []string{
		"/projects/" + f.proj.ID.String() + "/actors/" + f.projPriv.ID.String() + "/profile",
		"/profiles/by-handle/http-proj-priv",
	}
	allowedAuths := [][2]string{
		{"proj-priv-jwt", ""},
		{"proj-peer-jwt", ""},
		{"org-peer-jwt", ""},
		{"", "svc-key-fixture"},
	}
	for _, path := range paths {
		if rec := f.do(http.MethodGet, path, "", "", ""); rec.Code != http.StatusNotFound {
			t.Fatalf("anon GET %s want 404, got %d", path, rec.Code)
		}
		if rec := f.do(http.MethodGet, path, "proj-other-jwt", "", ""); rec.Code != http.StatusNotFound {
			t.Fatalf("other user GET %s want 404, got %d", path, rec.Code)
		}
		for _, auth := range allowedAuths {
			assertNoStoreResponse(t, "GET "+path, f.do(http.MethodGet, path, auth[0], auth[1], ""))
		}
	}
}

func (f *actorProfileHTTPFixture) testTogglePurgesEdgeCache(t *testing.T) {
	byIDPath := "/actors/" + f.platPub.ID.String() + "/profile"
	byHandlePath := "/profiles/by-handle/http-plat-pub"
	for _, p := range []string{byIDPath, byHandlePath} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, p, nil)
		if rec := f.proxy.do(req); rec.Code != http.StatusOK {
			t.Fatalf("prime GET %s: %d", p, rec.Code)
		}
	}

	putReq := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPut,
		byIDPath,
		strings.NewReader(`{"handle":"http-plat-pub","visibility":"private","profile":{"bio":"now-private"}}`),
	)
	putReq.Header.Set("Content-Type", "application/json")
	putReq.Header.Set("Authorization", "Bearer plat-pub-jwt")
	putRec := f.proxy.do(putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT visibility=private want 200, got %d (%s)", putRec.Code, putRec.Body.String())
	}
	purge := putRec.Header().Get(httpcache.PurgeHeader)
	if !strings.Contains(purge, cachetags.Profile(f.platPub.ID)) || !strings.Contains(purge, cachetags.ProfilesByHandle) {
		t.Fatalf("PUT must purge profile and by-handle tags, got %q", purge)
	}

	for _, p := range []string{byIDPath, byHandlePath} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, p, nil)
		if rec := f.proxy.do(req); rec.Code != http.StatusNotFound {
			t.Fatalf("post-purge anon GET %s want 404, got %d", p, rec.Code)
		}
	}
}

func (f *actorProfileHTTPFixture) testBatchProjectHTTP(t *testing.T) {
	path := "/projects/" + f.proj.ID.String() + "/profiles:batch"
	body, _ := json.Marshal(map[string]any{"actor_ids": []uuid.UUID{f.projPriv.ID, f.projPub.ID, uuid.New()}})

	anonRec := f.do(http.MethodPost, path, "", "", string(body))
	if anonRec.Code != http.StatusOK {
		t.Fatalf("anon batch want 200, got %d (%s)", anonRec.Code, anonRec.Body.String())
	}
	var anonResp struct {
		Items []models.ActorProfile `json:"items"`
	}
	_ = json.Unmarshal(anonRec.Body.Bytes(), &anonResp)
	if len(anonResp.Items) != 1 || anonResp.Items[0].ActorID != f.projPub.ID {
		t.Fatalf("anon batch want only projPub, got %+v", anonResp.Items)
	}

	svcRec := f.do(http.MethodPost, path, "", "svc-key-fixture", string(body))
	if svcRec.Code != http.StatusOK {
		t.Fatalf("svc batch want 200, got %d (%s)", svcRec.Code, svcRec.Body.String())
	}
	var svcResp struct {
		Items []models.ActorProfile `json:"items"`
	}
	_ = json.Unmarshal(svcRec.Body.Bytes(), &svcResp)
	if len(svcResp.Items) != 2 {
		t.Fatalf("svc batch want 2 items, got %+v", svcResp.Items)
	}
}

func (f *actorProfileHTTPFixture) testBatchPlatformHTTP(t *testing.T) {
	body, _ := json.Marshal(map[string]any{"actor_ids": []uuid.UUID{f.platPriv.ID, f.projPub.ID, uuid.New()}})

	anonRec := f.do(http.MethodPost, "/profiles:batch", "", "", string(body))
	if anonRec.Code != http.StatusOK {
		t.Fatalf("anon platform batch want 200, got %d (%s)", anonRec.Code, anonRec.Body.String())
	}
	var anonResp struct {
		Items []models.ActorProfile `json:"items"`
	}
	_ = json.Unmarshal(anonRec.Body.Bytes(), &anonResp)
	if len(anonResp.Items) != 0 {
		t.Fatalf("anon platform batch want 0 items, got %+v", anonResp.Items)
	}

	peerRec := f.do(http.MethodPost, "/profiles:batch", "org-peer-jwt", "", string(body))
	if peerRec.Code != http.StatusOK {
		t.Fatalf("peer platform batch want 200, got %d (%s)", peerRec.Code, peerRec.Body.String())
	}
	var peerResp struct {
		Items []models.ActorProfile `json:"items"`
	}
	_ = json.Unmarshal(peerRec.Body.Bytes(), &peerResp)
	if len(peerResp.Items) != 1 || peerResp.Items[0].ActorID != f.platPriv.ID {
		t.Fatalf("peer platform batch want only platPriv, got %+v", peerResp.Items)
	}
}
