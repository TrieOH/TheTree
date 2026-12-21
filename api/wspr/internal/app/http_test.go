package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	spec "wspr"
	"wspr/internal/features/admin"
	"wspr/internal/problems"
	"wspr/internal/seal"
	"wspr/internal/sqlc"
	"wspr/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/openapispec"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

const (
	adminEmail    = "sophia@example.com"
	adminPassword = "correct horse battery"
)

var testVault = seal.NewVault(bytes.Repeat([]byte{7}, 32))

// api is WSPR's real routes, auth and error answers over a test database.
type api struct {
	t       *testing.T
	pool    *pgxpool.Pool
	admins  *admin.Operations
	handler http.Handler
}

func newAPI(t *testing.T) *api {
	t.Helper()
	pool := testdb.Postgres(t, "../../db/migrations")
	database.UseConstraints(problems.Constraints())

	ops, err := openapispec.Operations(spec.OpenAPISpec)
	require.NoError(t, err)
	httpserver.UseProblems(problems.Mapper(nil), "http://wspr.test")
	httpserver.UseOperationProblems(ops, true)

	mux, handler := httpserver.NewRouter(httpserver.Config{
		AppName: "WSPR", CorsAllowedOrigins: "http://localhost", RateLimit: httpserver.RateLimit{Disabled: true},
	})
	err = mount(mux, pool, testVault, func(p httpserver.Primitives) (chains, error) { return httpserver.Chains(ops, p) })
	require.NoError(t, err)
	return &api{
		t: t, pool: pool, handler: handler,
		admins: admin.New(admin.Deps{Admin: admin.NewRepo(sqlc.New(pool)), Tx: database.NewPGXTxRunner(pool)}),
	}
}

type answer struct {
	t      *testing.T
	Status int
	Body   []byte
}

// call sends a request with the given Authorization token ("" for none).
func (a *api) call(token, method, path string, body any) answer {
	a.t.Helper()
	var payload bytes.Buffer
	if body != nil {
		require.NoError(a.t, json.NewEncoder(&payload).Encode(body))
	}
	req := httptest.NewRequestWithContext(a.t.Context(), method, path, &payload)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return answer{t: a.t, Status: rec.Code, Body: rec.Body.Bytes()}
}

func (r answer) into(status int, v any) {
	r.t.Helper()
	require.Equal(r.t, status, r.Status, string(r.Body))
	require.NoError(r.t, json.Unmarshal(r.Body, v))
}

// problem checks the answer is the problem with this status and slug.
func (r answer) problem(status int, slug string) {
	r.t.Helper()
	var p struct{ Type string }
	r.into(status, &p)
	require.Equal(r.t, "http://wspr.test/problems/"+slug, p.Type)
}

// login creates the super admin and logs in.
func (a *api) login() (token string) {
	a.t.Helper()
	_, err := a.admins.Create(a.t.Context(), "sophia", adminEmail, adminPassword)
	require.NoError(a.t, err)
	var session models.Session
	a.call("", http.MethodPost, "/admin/login", models.LoginInput{Email: adminEmail, Password: adminPassword}).
		into(http.StatusOK, &session)
	return session.Token
}
