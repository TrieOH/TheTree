package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDocs(t *testing.T) {
	r := newRig(t, answers{}) // it needs no login
	files, err := guides.ReadDir("guides")
	require.NoError(t, err)
	require.Len(t, files, len(guideNames))
	list := r.must("docs")
	for _, name := range guideNames {
		text := r.must("docs", name)
		about, _, _ := strings.Cut(text, "\n")
		require.Regexp(t, `(?m)^`+name+` +`+regexp.QuoteMeta(about)+`$`, list)
		for line := range strings.SplitSeq(text, "\n") {
			require.LessOrEqual(t, len(line), 80, line)
		}
		// Every command it mentions exists, and so does every guide.
		for _, m := range regexp.MustCompile(`(?m)^  wspr ([a-z]+)(?: ([a-z-]+))?`).FindAllStringSubmatch(text, -1) {
			if m[1] == "docs" {
				require.Contains(t, guideNames, m[2])
			} else {
				require.Contains(t, details, m[1], name)
			}
		}
	}
	_, err = r.wspr("", "docs", "nope")
	require.ErrorContains(t, err, `there's no guide called "nope". There are:`+"\n  setup\n")
}
