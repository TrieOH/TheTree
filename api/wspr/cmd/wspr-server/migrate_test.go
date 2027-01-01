package main

import (
	"testing"

	"lib/testing/pgtest"

	"github.com/stretchr/testify/require"
)

func TestMigrateFromNothing(t *testing.T) {
	pool := pgtest.Start(t).Empty(t).Pool
	applied, err := migrate(t.Context(), pool)
	require.NoError(t, err)
	require.Positive(t, applied)
	var secrets int
	require.NoError(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM secrets").Scan(&secrets))

	applied, err = migrate(t.Context(), pool)
	require.NoError(t, err)
	require.Zero(t, applied, "again changes nothing")
}
