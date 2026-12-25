package app

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"Informd/internal/authz"
	"Informd/internal/features/fields"
	"Informd/internal/features/forms"
	"Informd/internal/features/namespaces"
	"Informd/internal/features/responses"
	"Informd/internal/features/steps"
	"Informd/internal/openapi"
	"Informd/internal/problems"
	"Informd/internal/sqlc"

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
	httpserver.UseProblems(problems.Mapper(nil), "http://informd.test")
	httpserver.UseOperationProblems(problems.Operations, true)
	auth := func(ctx context.Context, _ string) (context.Context, error) {
		return idx.WithIdentity(ctx, &idx.Identity{Sub: idx.Subject{ID: owner}}), nil
	}
	chains, err := httpserver.Chains(problems.Operations, httpserver.Authenticators{JWT: auth, APIKey: auth}.Primitives())
	if err != nil {
		t.Fatal(err)
	}
	mux, handler := httpserver.NewRouter(httpserver.Config{
		AppName: "informd", CorsAllowedOrigins: "http://localhost", RateLimit: httpserver.RateLimit{Disabled: true},
	})
	db := sqlc.NewDB(pool)
	az := authz.New(db)
	openapi.Mount(mux, newServer(
		fields.NewHandlers(fields.New(fields.Deps{DB: db, Authz: az})),
		forms.NewHandlers(forms.New(forms.Deps{DB: db, Authz: az})),
		namespaces.NewHandlers(namespaces.New(namespaces.Deps{DB: db, Authz: az})),
		responses.NewHandlers(responses.New(responses.Deps{DB: db})),
		steps.NewHandlers(steps.New(steps.Deps{DB: db, Authz: az})),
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

// What people send is checked by its type, in every route, and so is each item
// of a bulk edit.
func TestValuesOverHTTP(t *testing.T) {
	send := newRequests(t, uuid.New())
	form := idOf(t, send(http.MethodPost, "/forms", `{"title":"Form"}`, http.StatusCreated, ""))
	steps := "/forms/" + form + "/steps"
	step := idOf(t, send(http.MethodPost, steps, `{"title":"Step","position_hint":1}`, http.StatusCreated, ""))

	send(http.MethodPost, steps, `{"title":"Step","position_hint":-1}`, http.StatusBadRequest, `"field":"position_hint"`)
	send(http.MethodPost, steps, `{"title":"Step"}`, http.StatusBadRequest, `"field":"position_hint"`)
	send(http.MethodPut, steps, `[{"id":"`+step+`","title":"Step","position_hint":1},{"id":"`+step+`","title":"","position_hint":-1}]`,
		http.StatusBadRequest, `"field":"[1].position_hint"`)
	send(http.MethodPut, steps, `[{"id":"`+step+`","title":"New","position_hint":2}]`, http.StatusNoContent, "")
	send(http.MethodPut, steps+"/"+step+"/fields", `[{"id":"`+step+`","key":"k","title":"T","type":"string","position_hint":-1}]`,
		http.StatusBadRequest, `"field":"[0].position_hint"`)
	send(http.MethodPost, "/forms/"+form+"/open", "", http.StatusOK, "")
	send(http.MethodPost, "/forms/"+form+"/responses", `{"email":"nope","answers":[]}`, http.StatusBadRequest, `"field":"email"`)
}
