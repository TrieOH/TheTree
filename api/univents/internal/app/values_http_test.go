package app

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"univents/internal/authz"
	"univents/internal/features/badges"
	"univents/internal/features/editions"
	"univents/internal/features/events"
	"univents/internal/features/products"
	"univents/internal/features/programs"
	"univents/internal/features/signatures"
	"univents/internal/features/ticket_types"
	"univents/internal/openapi"
	"univents/internal/problems"
	"univents/internal/sqlc"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/testdb"
)

// request sends a request as owner through the real routes, and wants the
// status and, in the answer, some text.
type request func(method, path, body string, status int, contains string) string

func newRequests(t *testing.T, owner uuid.UUID) request {
	t.Helper()
	pool := testdb.Postgres(t, "../../db/migrations")
	database.UseConstraints(problems.Constraints())
	httpserver.UseProblems(problems.Mapper(nil), "http://univents.test")
	httpserver.UseOperationProblems(problems.Operations, true)
	auth := func(ctx context.Context, _ string) (context.Context, error) {
		return idx.WithIdentity(ctx, &idx.Identity{Sub: idx.Subject{ID: owner}}), nil
	}
	chains, err := httpserver.Chains(problems.Operations, httpserver.Authenticators{JWT: auth, APIKey: auth}.Primitives())
	if err != nil {
		t.Fatal(err)
	}
	mux, handler := httpserver.NewRouter(httpserver.Config{
		AppName: "univents", CorsAllowedOrigins: "http://localhost", RateLimit: httpserver.RateLimit{Disabled: true},
	})
	db := sqlc.NewDB(pool)
	az := authz.New(db)
	badgesOps := badges.New(badges.Deps{DB: db, Authz: az})
	openapi.Mount(mux, newServer(
		nil, // badges
		nil, // certifications
		nil, // checkouts
		editions.NewHandlers(editions.New(editions.Deps{DB: db, Authz: az, Badges: badgesOps})),
		events.NewHandlers(events.New(events.Deps{DB: db, Authz: az, Badges: badgesOps})),
		nil, // payments
		products.NewHandlers(products.New(products.Deps{DB: db, Authz: az})),
		programs.NewHandlers(programs.New(programs.Deps{DB: db, Authz: az})),
		nil, // purchases
		signatures.NewHandlers(signatures.New(signatures.Deps{DB: db, Authz: az})),
		nil, // store
		ticket_types.NewHandlers(ticket_types.New(ticket_types.Deps{DB: db, Authz: az})),
		nil, // webhooks
		nil, // ws
	), chains)

	return func(method, path, body string, status int, contains string) string {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != status || !strings.Contains(rec.Body.String(), contains) {
			t.Errorf("%s %s %s: %d %s, want %d with %s", method, path, body, rec.Code, rec.Body, status, contains)
		}
		return rec.Body.String()
	}
}

func idOf(t *testing.T, body string) string {
	t.Helper()
	_, rest, ok := strings.Cut(body, `"id":"`)
	if !ok {
		t.Fatalf("no id in %s", body)
	}
	id, _, _ := strings.Cut(rest, `"`)
	return id
}

// What people send is checked by its type, in every route.
func TestValuesOverHTTP(t *testing.T) {
	send := newRequests(t, uuid.New())
	event := "/events/" + idOf(t, send(http.MethodPost, "/events", `{"full_name":"SCTI","slug":"SCTI","contact_email":" Ana@X.dev "}`, http.StatusCreated, `"contact_email":"ana@x.dev"`))
	send(http.MethodPost, "/events", `{"full_name":"SCTI","slug":"a/b"}`, http.StatusBadRequest, `"field":"slug"`)
	send(http.MethodPost, "/events", `{"full_name":"SCTI","slug":"`+strings.Repeat("a", 33)+`"}`, http.StatusBadRequest, `"field":"slug"`)

	// The front sends back the storage key of the logo the event has.
	patch := func(logo string) string { return `{"full_name":"SCTI","slug":"SCTI","logo_url":` + logo + `}` }
	send(http.MethodPatch, event, patch(`"events/0195f3a1/logo/0195f3a1-scti.jpeg"`), http.StatusOK, `"logo_url":"events/0195f3a1/logo/0195f3a1-scti.jpeg"`)
	send(http.MethodPatch, event, patch(`"javascript:alert(1)"`), http.StatusBadRequest, `"field":"logo_url"`)
	send(http.MethodPatch, event, patch(`null`), http.StatusOK, `"logo_url":null`)

	edition := "/editions/" + idOf(t, send(http.MethodPost, event+"/editions",
		`{"name":"2026","slug":"SCTI-2026","starts_at":"2027-03-01T12:00:00Z","ends_at":"2027-03-02T12:00:00Z"}`, http.StatusCreated, ""))
	send(http.MethodPost, edition+"/ticket-types", `{"name":"VIP","access_level":-1,"price_cents":0}`, http.StatusBadRequest, `"field":"access_level"`)
	send(http.MethodPost, edition+"/ticket-types", `{"name":"VIP","access_level":0,"price_cents":-1}`, http.StatusBadRequest, `"field":"price_cents"`)
	send(http.MethodPost, edition+"/ticket-types", `{"name":"Free","access_level":0,"price_cents":0}`, http.StatusCreated, `"price_cents":0`)
	send(http.MethodPost, edition+"/products", `{"name":"Shirt","vendor_code":"a","variant_vendor_code":"ab","price":1}`, http.StatusBadRequest, `"field":"vendor_code"`)
	send(http.MethodPost, "/signature-requests/fulfill?token=x", `{"image_url":"javascript:alert(1)"}`, http.StatusBadRequest, `"field":"image_url"`)
}
