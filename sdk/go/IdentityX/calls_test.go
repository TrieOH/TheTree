package idx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

const ownKey = "test-api-key"

var ourProject = uuid.New()

func clientFor(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client, err := NewClient(Config{BaseURL: srv.URL, APIKey: ownKey, ProjectID: ourProject})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func answer(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// IdentityX reads an API key before a token, so a person's request that also
// had the Backend's key would act on the Backend's account.
func TestCallsForSomeoneElseLeaveOurKeyOut(t *testing.T) {
	var path, key, auth string
	client := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		path, key, auth = r.Method+" "+r.URL.Path, r.Header.Get("X-API-Key"), r.Header.Get("Authorization")
		if r.URL.Path == "/auth/deactivate" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		answer(w, http.StatusOK, `{"subject":{"project_id":"`+ourProject.String()+`"}}`)
	})
	ctx := context.Background()

	cases := map[string]struct {
		call            func() error
		path, key, auth string
	}{
		"deactivate": {
			func() error { return client.Actors.Deactivate(ctx, "their-token") },
			"POST /auth/deactivate", "", "Bearer their-token",
		},
		"introspect a token": {
			func() error { _, err := client.Tokens.Introspect(ctx, "their-token"); return err },
			"GET /auth/introspect", "", "Bearer their-token",
		},
		"introspect a key": {
			func() error { _, err := client.Tokens.IntrospectAPIKey(ctx, "their-key"); return err },
			"GET /auth/introspect", "their-key", "",
		},
		"our own": {
			func() error { _, err := client.Actors.GetByEmail(ctx, "a@example.com"); return err },
			"GET /projects/" + client.projectID.String() + "/actors/a@example.com:by_email", ownKey, "",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := tc.call()
			if err != nil {
				t.Fatal(err)
			}
			if path != tc.path || key != tc.key || auth != tc.auth {
				t.Fatalf("sent %q, key %q, auth %q; want %q, %q, %q", path, key, auth, tc.path, tc.key, tc.auth)
			}
		})
	}
}

func TestIntrospectReadsTheIdentity(t *testing.T) {
	body := `{"subject":{"id":"019a0000-0000-7000-8000-000000000001","type":"human"},"cred":{"type":"token"},` +
		`"has_password":false,"legal_acceptance_required":true}`
	client := clientFor(t, func(w http.ResponseWriter, _ *http.Request) { answer(w, http.StatusOK, body) })

	ident, err := client.Tokens.Introspect(context.Background(), "t")
	if err != nil {
		t.Fatal(err)
	}
	if ident.HasPassword || !ident.NeedsPasswordSetup() || !ident.LegalAcceptanceRequired {
		t.Fatalf("identity = %+v", ident)
	}

	body = `{"subject":{"type":"service","project_id":"` + ourProject.String() + `"},"cred":{"type":"api_key"},"has_password":false,"legal_acceptance_required":false}`
	ident, err = client.Tokens.IntrospectAPIKey(context.Background(), "k")
	if err != nil {
		t.Fatal(err)
	}
	if ident.NeedsPasswordSetup() {
		t.Fatal("a service never has to set a password")
	}
}

// IdentityX says who any valid key belongs to, so the project is ours to check.
func TestIntrospectRefusesKeysOfOtherProjects(t *testing.T) {
	for name, project := range map[string]string{"another project's": `"` + uuid.New().String() + `"`, "no project's": "null"} {
		t.Run(name, func(t *testing.T) {
			client := clientFor(t, func(w http.ResponseWriter, _ *http.Request) {
				answer(w, http.StatusOK, `{"subject":{"type":"human","project_id":`+project+`},"cred":{"type":"api_key"}}`)
			})
			ident, err := client.Tokens.IntrospectAPIKey(context.Background(), "k")
			if ident != nil || !IsUnauthorized(err) {
				t.Fatalf("got %+v, %v; want a 401", ident, err)
			}
		})
	}
}

func TestIdentityFromClaims(t *testing.T) {
	v := newVerifier(t)
	for name, required := range map[string]bool{"without a password": true, "with a password": false} {
		t.Run(name, func(t *testing.T) {
			token := v.sign(t, jwt.MapClaims{
				"iss": DefaultIssuer, "aud": []string{v.client.projectID.String()}, "exp": time.Now().Add(time.Hour).Unix(),
				"subject": map[string]any{
					"id": uuid.New().String(), "type": "human", "domain": "app.example.com",
					"password_setup_required": required, "legal_acceptance_due": "2020-01-31T03:00:00Z",
				},
			})
			claims, err := v.client.Tokens.VerifyAccessToken(context.Background(), token)
			if err != nil {
				t.Fatal(err)
			}
			ident := IdentityFromClaims(claims)
			if ident.Sub.ID != claims.Sub.ID || ident.Sub.Domain == nil || ident.Cred.Type != TokenCredentialType {
				t.Fatalf("identity = %+v", ident)
			}
			if ident.NeedsPasswordSetup() != required || ident.HasPassword == required {
				t.Fatalf("NeedsPasswordSetup = %v, HasPassword = %v", ident.NeedsPasswordSetup(), ident.HasPassword)
			}
			if !ident.LegalAcceptanceOverdue(time.Now()) {
				t.Fatal("the legal deadline was lost")
			}
		})
	}
}

func TestBatchGetSplitsLongLists(t *testing.T) {
	var sizes []int
	client := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ActorIDs []uuid.UUID `json:"actor_ids"`
		}
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			t.Errorf("body: %v", err)
		}
		sizes = append(sizes, len(body.ActorIDs))
		items := make([]map[string]any, 0, len(body.ActorIDs))
		for _, id := range body.ActorIDs {
			items = append(items, map[string]any{"id": id, "deactivated_at": "2026-12-01T00:00:00Z"})
		}
		out, _ := json.Marshal(map[string]any{"items": items})
		answer(w, http.StatusOK, string(out))
	})

	ids := make([]uuid.UUID, 201)
	for i := range ids {
		ids[i] = uuid.New()
	}
	actors, err := client.Actors.BatchGet(context.Background(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(sizes) != 2 || sizes[0] != 200 || sizes[1] != 1 {
		t.Fatalf("request sizes = %v, want [200 1]", sizes)
	}
	if len(actors) != 201 || actors[200].ID != ids[200] || actors[0].DeactivatedAt == nil {
		t.Fatalf("got %d actors, first %+v", len(actors), actors[0])
	}

	actors, err = client.Actors.BatchGet(context.Background(), nil)
	if err != nil || len(actors) != 0 || len(sizes) != 2 {
		t.Fatalf("empty list: %d actors, %v, %d requests", len(actors), err, len(sizes))
	}
}

func TestAPIErrorKeepsTheProblemsMembers(t *testing.T) {
	client := clientFor(t, func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusForbidden, `{"type":"https://api.identityx.test/problems/legal-acceptance-overdue",`+
			`"title":"Forbidden","status":403,"detail":"accept","documents":["terms"]}`)
	})
	apiErr, ok := errors.AsType[*APIError](client.Actors.Deactivate(context.Background(), "t"))
	if !ok || apiErr.Slug() != "legal-acceptance-overdue" {
		t.Fatalf("APIError = %+v", apiErr)
	}
	var documents []string
	if !apiErr.Member("documents", &documents) || len(documents) != 1 || documents[0] != "terms" {
		t.Fatalf("documents = %v", documents)
	}
	if apiErr.Member("nope", &documents) {
		t.Fatal("a member the problem doesn't have was found")
	}
	if slug := (&APIError{StatusCode: 502}).Slug(); slug != "" {
		t.Fatalf("slug of a non-problem = %q", slug)
	}
}

func TestNewClientNamesTheMissingField(t *testing.T) {
	whole := Config{BaseURL: "http://x", APIKey: "k", ProjectID: uuid.New()}
	for field, blank := range map[string]func(*Config){
		"BaseURL":   func(c *Config) { c.BaseURL = "" },
		"APIKey":    func(c *Config) { c.APIKey = "" },
		"ProjectID": func(c *Config) { c.ProjectID = uuid.Nil() },
	} {
		cfg := whole
		blank(&cfg)
		_, err := NewClient(cfg)
		got, ok := errors.AsType[*ConfigError](err)
		if !ok || got.Field != field {
			t.Errorf("without %s: %v", field, err)
		}
	}
}

func TestProfiles(t *testing.T) {
	const profile = `{"actor_id":"019a0000-0000-7000-8000-000000000001","handle":"ana","pfp_url":null,` +
		`"visibility":"private","profile":{"name":"Ana"},"schema_version":2,"outdated":false,"updated_at":"2026-12-01T00:00:00Z"}`
	var path string
	client := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.Method + " " + r.URL.Path
		if r.Method == http.MethodPost {
			answer(w, http.StatusOK, `{"items":[`+profile+`]}`)
			return
		}
		answer(w, http.StatusOK, profile)
	})
	project := "/projects/" + client.projectID.String()
	id := uuid.New()

	one, err := client.Profiles.Get(context.Background(), id)
	if err != nil || path != "GET "+project+"/actors/"+id.String()+"/profile" {
		t.Fatalf("Get asked %q: %v", path, err)
	}
	if one.Visibility != PrivateProfileVisibility || *one.Handle != "ana" || string(one.Data) != `{"name":"Ana"}` {
		t.Fatalf("profile = %+v", one)
	}
	many, err := client.Profiles.BatchGet(context.Background(), []uuid.UUID{id})
	if err != nil || path != "POST "+project+"/profiles:batch" || len(many) != 1 {
		t.Fatalf("BatchGet asked %q and got %d: %v", path, len(many), err)
	}
}
