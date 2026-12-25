package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMenuKeys(t *testing.T) {
	for typed, want := range map[string]struct {
		at  int
		did choice
	}{
		"\r":                 {0, chosen},
		"\x1b[B\r":           {1, chosen},
		"\x1bOB\x1bOB\r":     {2, chosen},
		"\x1b[A":             {2, choosingStill}, // around the end
		"\x1b[B\x1b[B\x1b[B": {0, choosingStill},
		"jjk\n":              {1, chosen},
		"x\x1b[C\x1b[D":      {0, choosingStill},
		"\x1b":               {0, left},
		"\x03":               {0, left},
		"\x1b[Bq":            {1, left},
	} {
		m := menu{names: []string{"a", "b", "c"}}
		did, pending := m.press(typed)
		require.Equal(t, want.did, did, "%q", typed)
		require.Equal(t, want.at, m.at, "%q", typed)
		require.Empty(t, pending)
	}
}

func TestMenuKeyInTwoParts(t *testing.T) {
	m := menu{names: []string{"a", "b"}}
	did, pending := m.press("\x1b[")
	require.Equal(t, choosingStill, did)
	did, _ = m.press(pending + "B\r")
	require.Equal(t, chosen, did)
	require.Equal(t, 1, m.at)
}

func TestMenuLines(t *testing.T) {
	m := menu{question: "Which project?", names: []string{"rig/app", "rig/web", "you/api"}, at: 1, inUse: "rig/web"}
	require.Equal(t, []string{
		"? Which project?  ↑ ↓ and Enter",
		"  rig",
		"    app",
		"  ❯ web  ● in use",
		"  you",
		"    api",
	}, m.lines(style{}, 20))

	for m.at = range m.names { // too long for the terminal: the arrow stays in sight
		lines := m.lines(style{}, 3)
		require.Len(t, lines, 3)
		require.Regexp(t, "❯", lines[1]+lines[2])
	}
}
