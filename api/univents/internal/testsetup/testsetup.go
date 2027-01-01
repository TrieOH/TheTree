// Package testsetup is for tests only: a migrated database, and what Univents is
// configured with. A test starts with testsetup/api, which runs the whole app
// over them.
package testsetup

import (
	"path/filepath"
	"runtime"
	"testing"

	"lib/testing/pgtest"
)

// AppURL is where the Univents front is in tests.
const AppURL = "https://events.test"

// HmacSecret signs signature requests and certificates in tests.
const HmacSecret = "test-secret"

// Postgres is a migrated database, only for the test.
func Postgres(tb testing.TB) *pgtest.Database {
	tb.Helper()
	_, file, _, _ := runtime.Caller(0) //nolint:dogsled // only the file matters
	return pgtest.Start(tb).Migrated(tb, filepath.Join(filepath.Dir(file), "../../db/migrations"))
}
