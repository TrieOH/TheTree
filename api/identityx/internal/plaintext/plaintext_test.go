package plaintext

import "testing"

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"  two\r\nlines\tand a tab ":      "two\nlines\tand a tab",
		"nul\x00 and \x1b[31mescape":      "nul and [31mescape",
		"\u202egnp.exe\u202c, z\u200bero": "gnp.exe, zero",
		"broken \xff utf-8":               "broken  utf-8",
		"<b>kept</b> as é typed 👩‍👧":      "<b>kept</b> as é typed 👩‍👧",
		"\x00 \n ":                        "",
	} {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}
