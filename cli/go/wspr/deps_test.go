package main

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Other services ship this binary and strangers install it, so it stays small:
// nothing from the backends, and no database access (ADR-0028).
func TestItStaysSmall(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", ".").Output()
	require.NoError(t, err)

	deps := string(out)
	assert.Contains(t, deps, "trieoh.com/wspr/servicekey")
	assert.NotContains(t, deps, "github.com/TrieOH/")
	assert.NotContains(t, deps, "github.com/jackc/pgx")
}
