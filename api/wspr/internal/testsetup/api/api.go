// Package api is for tests only: WSPR as it runs in production, over a test's
// database. Its tests are in the external test package of the feature they are
// about, because it imports every feature.
package api

import (
	"bytes"
	"net/http"
	"path/filepath"
	"runtime"
	"testing"

	"wspr/gen/db"
	"wspr/internal/app"
	"wspr/internal/features/admin"
	"wspr/internal/features/secrets"
	"wspr/models"

	"lib/testing/apitest"
	"lib/testing/pgtest"

	"github.com/stretchr/testify/require"
)

const (
	AdminEmail    = "sophia@example.com"
	AdminPassword = "correct horse battery"
)

var rootKey = secrets.RootKey(bytes.Repeat([]byte{7}, 32))

// Vault has the root key of every test.
var Vault = secrets.NewVault(rootKey)

// API is a running WSPR over a database only for the test.
type API struct {
	*apitest.App

	T      *testing.T
	DB     *pgtest.Database
	Admins *admin.Operations
}

func New(t *testing.T) *API {
	t.Helper()
	database := pgtest.Start(t).Migrated(t, migrations())
	cfg := app.Config{RootKey: rootKey, Postgres: database.Config()}
	cfg.AppName, cfg.APIURL, cfg.ClientIPHeader, cfg.DisableRateLimit, cfg.DebugMode = "WSPR", "http://wspr.test", "none", true, true
	return &API{
		App: apitest.Open(t, app.New(cfg)), T: t, DB: database,
		Admins: admin.New(admin.Deps{DB: db.NewDB(database.Pool)}),
	}
}

// Login creates the super admin and logs in.
func (a *API) Login() (token string) {
	a.T.Helper()
	_, err := a.Admins.Create(a.T.Context(), "sophia", AdminEmail, AdminPassword)
	require.NoError(a.T, err)
	return a.Call(http.MethodPost, "/admin/login", models.LoginInput{Email: AdminEmail, Password: AdminPassword}).
		Read[models.Session](http.StatusOK).Token
}

func migrations() string {
	_, file, _, _ := runtime.Caller(0) //nolint:dogsled // only the file matters
	return filepath.Join(filepath.Dir(file), "../../../db/migrations")
}

// List is a list, as WSPR answers one.
type List[T any] struct{ Items []T }
