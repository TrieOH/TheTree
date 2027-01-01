// Package testsetup is for tests only: a migrated database, and the keys the
// tests encrypt with. A test starts with testsetup/api, which runs the whole
// app over them.
package testsetup

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"IdentityX/models"
	"lib/crypto"
	"lib/testing/pgtest"
)

// Postgres is a migrated database, only for the test.
func Postgres(tb testing.TB) *pgtest.Database {
	tb.Helper()
	_, file, _, _ := runtime.Caller(0) //nolint:dogsled // only the file matters
	return pgtest.Start(tb).Migrated(tb, filepath.Join(filepath.Dir(file), "../../db/migrations"))
}

// EncryptionKey is ENCRYPTION_KEY in tests.
var EncryptionKey = strings.Repeat("ab", 32)

// Hasher hashes with the same key.
var Hasher = func() *crypto.Hasher {
	h, err := crypto.NewHasher(EncryptionKey, models.PersonHashLabel)
	if err != nil {
		panic(err)
	}
	return h
}()

// Vault seals and opens test keys with a fixed master key.
var Vault = func() *crypto.Vault {
	v, err := crypto.NewVault(EncryptionKey)
	if err != nil {
		panic(err)
	}
	return v
}()
