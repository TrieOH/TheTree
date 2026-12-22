// Package plaintext cleans text that one person types and another one reads.
package plaintext

import (
	"net/mail"
	"strings"
	"unicode"
)

// Clean trims s and drops what plain text doesn't have: broken UTF-8, control
// characters other than line breaks and tabs, and the invisible marks that
// reorder or hide text.
func Clean(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\r\n", "\n")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r), r == '\u200b', r == '\ufeff':
			return -1
		}
		return r
	}, s))
}

// EmailAddress is s trimmed, and whether it's a bare email address. The
// parser also reads `Help <help@example.com>`, which isn't one.
func EmailAddress(s string) (string, bool) {
	s = strings.TrimSpace(s)
	addr, err := mail.ParseAddress(s)
	return s, err == nil && addr.Address == s
}
