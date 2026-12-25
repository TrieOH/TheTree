package main

import (
	"testing"

	"github.com/TrieOH/ts/kit/testdb"
	"github.com/stretchr/testify/require"
)

func TestMigrateFromNothing(t *testing.T) {
	pool := testdb.Postgres(t, "")
	applied, err := migrate(t.Context(), pool)
	require.NoError(t, err)
	require.Positive(t, applied)
	var secrets int
	require.NoError(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM secrets").Scan(&secrets))

	applied, err = migrate(t.Context(), pool)
	require.NoError(t, err)
	require.Zero(t, applied, "again changes nothing")
}
