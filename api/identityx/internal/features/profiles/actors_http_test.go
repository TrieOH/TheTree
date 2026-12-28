package profiles_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/db"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
)

type actorProfileHTTPFixture struct {
	router      http.Handler
	tokens      map[string]string // by the names the tests use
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

func seedProfileHTTPActors(t *testing.T, w *testsetup.World) *actorProfileHTTPFixture {
	t.Helper()
	ctx, queries := context.Background(), w.DB

	regProj := func(projectID uuid.UUID, email string) *models.Actor {
		return w.Actor(email, testsetup.InProject(projectID), testsetup.WithHash("h"))
	}

	f := &actorProfileHTTPFixture{
		platPriv: w.Actor("priv-plat@trieoh.com", testsetup.WithHash("h")),
		platPub:  w.Actor("pub-plat@trieoh.com", testsetup.WithHash("h")),
		orgPeer:  w.Actor("org-peer@trieoh.com", testsetup.WithHash("h")),
		projPeer: w.Actor("proj-peer@trieoh.com", testsetup.WithHash("h")),
		outsider: w.Actor("outsider-plat@trieoh.com", testsetup.WithHash("h")),
	}

	org := w.Org(f.platPriv, "http-org")
	w.OrgMember(org, f.orgPeer, models.OrganizationRoleMember)
	f.proj = w.Project(f.platPriv, org, "httpproj")
	w.ProjectMember(f.proj, f.projPeer, models.ProjectRoleMember)

	f.projPriv = regProj(f.proj.ID, "p1@app.com")
	f.projPub = regProj(f.proj.ID, "p2@app.com")
	f.projOther = regProj(f.proj.ID, "p3@app.com")
	f.projService = w.Actor("svc@app.com", testsetup.InProject(f.proj.ID), testsetup.OfType(models.ServiceActorType))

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
		_, err := queries.UpsertActorProfile(ctx, db.UpsertActorProfileParams{
			ActorID: &s.id, Handle: &s.handle, Visibility: new(string(s.vis)), Profile: json.RawMessage(s.bio), SchemaVersion: 1,
		})
		if err != nil {
			t.Fatalf("seed profile %s: %v", s.handle, err)
		}
	}

	return f
}

func newActorProfileHTTPFixture(t *testing.T) *actorProfileHTTPFixture {
	t.Helper()
	idx := api.New(t)
	f := seedProfileHTTPActors(t, idx.World)
	f.tokens = map[string]string{
		"plat-priv-jwt":   idx.Token(t, f.platPriv),
		"plat-pub-jwt":    idx.Token(t, f.platPub),
		"org-peer-jwt":    idx.Token(t, f.orgPeer),
		"proj-peer-jwt":   idx.Token(t, f.projPeer),
		"outsider-jwt":    idx.Token(t, f.outsider),
		"proj-priv-jwt":   idx.Token(t, f.projPriv),
		"proj-other-jwt":  idx.Token(t, f.projOther),
		"svc-key-fixture": idx.APIKeyOf(t, f.projService),
	}
	f.router = idx.Handler
	f.proxy = newIdxEdgeProxy(f.router)
	return f
}

func (f *actorProfileHTTPFixture) do(method, path, bearer, apiKey, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader([]byte(body)))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+f.tokens[bearer])
	}
	if apiKey != "" {
		req.Header.Set("X-API-Key", f.tokens[apiKey])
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
	putReq.Header.Set("Authorization", "Bearer "+f.tokens["plat-pub-jwt"])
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
