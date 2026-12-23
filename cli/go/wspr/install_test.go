package main

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// go install trieoh.com/wspr finds the code through a line on our site.
func TestTheSiteSaysWhereWsprIs(t *testing.T) {
	page, err := os.ReadFile("../../../front/trieoh/public/wspr.html")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("not in TheTree")
	}
	require.NoError(t, err)
	require.Contains(t, string(page), `<meta name="go-import" content="trieoh.com/wspr git https://github.com/TrieOH/TheTree cli/go/wspr" />`)
}
