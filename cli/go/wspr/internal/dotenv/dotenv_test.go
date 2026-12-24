package dotenv

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	got, err := Parse("\ufeff# header\r\n" + `
BARE=value
  export SPACED = with spaces   # comment
BLANK=
BLANK_COMMENT=      # [required]
HASH=a#b
URL=postgres://h/db?x=1&y=$2
DOLLAR=pa$$word$HOME
SINGLE='a "b" \n $c # d'
DOUBLE="a\n\"b\" \$c \q # d" # comment
MULTI="-----BEGIN-----
line two
-----END-----"
AFTER=1
EMPTY=""
UTF8=café`)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"BARE":          "value",
		"SPACED":        "with spaces",
		"BLANK":         "",
		"BLANK_COMMENT": "",
		"HASH":          "a#b",
		"URL":           "postgres://h/db?x=1&y=$2",
		"DOLLAR":        "pa$$word$HOME",
		"SINGLE":        `a "b" \n $c # d`,
		"DOUBLE":        "a\n\"b\" $c \\q # d",
		"MULTI":         "-----BEGIN-----\nline two\n-----END-----",
		"AFTER":         "1",
		"EMPTY":         "",
		"UTF8":          "café",
	}, got)
}

func TestParseErrorsNameTheLineAndNeverTheValue(t *testing.T) {
	for input, want := range map[string]string{
		"A=1\nhunter2":             "line 2: expected NAME=value",
		"A=\"x\ny\"\n\nB='hunter2": "line 4: B: no closing '",
		"A=\"hunter2\" hunter2":    `line 1: A: unexpected text after the closing "`,
		"A=1\n# c\nA=hunter2":      "line 3: A is there twice",
		"1A=hunter2":               "line 1: expected NAME=value",
	} {
		_, err := Parse(input)
		require.EqualError(t, err, want)
	}
}

func FuzzFormatRoundTrip(f *testing.F) {
	for _, seed := range []string{"", "plain", "a b", "a#b", " # c", "$HOME", `\n`, "a\nb\r\n", `"'` + "`", "\t", "\ufeff"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		got, err := Parse(Format("NAME", value))
		require.NoError(t, err)
		assert.Equal(t, value, got["NAME"])
	})
}
