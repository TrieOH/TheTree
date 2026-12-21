package main

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Other services ship this binary, so it stays small and never gets
// database access (ADR-0028).
func TestClientHasNoDatabaseCode(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", ".").Output()
	require.NoError(t, err)

	deps := string(out)
	assert.Contains(t, deps, "wspr/cmd/wspr")
	assert.NotContains(t, deps, "github.com/jackc/pgx")
	assert.NotContains(t, deps, "wspr/internal/sqlc")
}
