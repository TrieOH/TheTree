// Package api is for tests only: WSPR as app.Build puts it together, over a test's
// database. Its tests are in the external test package of the feature they are
// about, because it imports every feature.
package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"

	spec "wspr"
	"wspr/gen/db"
	"wspr/gen/problems"
	"wspr/internal/app"
	"wspr/internal/features/admin"
	"wspr/internal/features/secrets"
	"wspr/models"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/backendtest"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

const (
	AdminEmail    = "sophia@example.com"
	AdminPassword = "correct horse battery"
)

var rootKey = secrets.RootKey(bytes.Repeat([]byte{7}, 32))

// Vault has the root key of every test.
var Vault = secrets.NewVault(rootKey)

// API is WSPR's real routes, auth and error answers over a test database.
type API struct {
	T       *testing.T
	Pool    *pgxpool.Pool
	Admins  *admin.Operations
	Handler http.Handler
}

func New(t *testing.T) *API {
	t.Helper()
	pool := testdb.Postgres(t, migrations())
	database.UseConstraints(problems.Constraints())

	cfg := app.Config{RootKey: rootKey}
	cfg.APIURL, cfg.ClientIPHeader, cfg.DisableRateLimit, cfg.DebugMode = "http://wspr.test", "none", true, true
	handler := backendtest.Open(t, backend.App{
		Name: "WSPR", Spec: spec.OpenAPISpec, Operations: problems.Operations, Server: cfg.Server, Errors: problems.Mapper(nil), Build: app.Build(cfg),
	}, func(d *backend.Deps) { d.DB = pool })
	return &API{
		T: t, Pool: pool, Handler: handler,
		Admins: admin.New(admin.Deps{DB: db.NewDB(pool)}),
	}
}

type Answer struct {
	T      *testing.T
	Status int
	Body   []byte
}

// Call sends a request with the given Authorization token ("" for none).
func (a *API) Call(token, method, path string, body any) Answer {
	a.T.Helper()
	var payload bytes.Buffer
	if body != nil {
		require.NoError(a.T, json.NewEncoder(&payload).Encode(body))
	}
	req := httptest.NewRequestWithContext(a.T.Context(), method, path, &payload)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.Handler.ServeHTTP(rec, req)
	return Answer{T: a.T, Status: rec.Code, Body: rec.Body.Bytes()}
}

func (r Answer) Into(status int, v any) {
	r.T.Helper()
	require.Equal(r.T, status, r.Status, string(r.Body))
	require.NoError(r.T, json.Unmarshal(r.Body, v))
}

// Problem checks the answer is the problem with this status and slug.
func (r Answer) Problem(status int, slug string) {
	r.T.Helper()
	var p struct{ Type string }
	r.Into(status, &p)
	require.Equal(r.T, "http://wspr.test/problems/"+slug, p.Type)
}

// Login creates the super admin and logs in.
func (a *API) Login() (token string) {
	a.T.Helper()
	_, err := a.Admins.Create(a.T.Context(), "sophia", AdminEmail, AdminPassword)
	require.NoError(a.T, err)
	var session models.Session
	a.Call("", http.MethodPost, "/admin/login", models.LoginInput{Email: AdminEmail, Password: AdminPassword}).
		Into(http.StatusOK, &session)
	return session.Token
}

func migrations() string {
	_, file, _, _ := runtime.Caller(0) //nolint:dogsled // only the file matters
	return filepath.Join(filepath.Dir(file), "../../../db/migrations")
}

// List is a list, as WSPR answers one.
type List[T any] struct{ Items []T }
