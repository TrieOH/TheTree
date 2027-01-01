package oracles_test

// Oracle: domain normalization.
//
// Owns Normalize and Register. It generates hosts from labels whose answer
// it knows, writes each one many ways (case, Unicode or punycode, full-width
// dots, a trailing dot, whitespace, a scheme, user info, a port, a path, a
// query, a fragment), and checks that every way lands on the same stored
// hostname; it generates IPs in the spellings browsers read, invalid hosts
// and random text, and checks what is refused and what comes out.
//
// Laws (approved by Sophia Hoffmann, MintzyG, 2026-12-08):
//
//  N1 Idempotent. For every accepted input, normalizing the output again
//     gives the same output.
//     Authority: the Normalize doc ("the bare hostname stored and
//     verified"); SetDomain's "the same domain again is a no-op".
//
//  N2 A real hostname. Every output is lowercase ASCII letters, digits and
//     hyphens, in two or more labels of 1 to 63 characters, at most 253 in
//     all, no label starting or ending with a hyphen, and never an IP in any
//     spelling a browser reads as one (a last label that is all digits, or
//     0x and hex).
//     Authority: the Normalize doc; decision (finding 1): the WHATWG URL
//     rule for "ends in a number".
//
//  N3 One host, one answer. For every host and every way of writing it
//     listed above, Normalize answers what it answers for the bare host.
//     Authority: the Normalize doc ("lowercase, punycode, no scheme, port,
//     path or trailing dot"), the spec ("A URL is accepted and stripped to
//     its host"); decision (finding 2): a query or fragment marks a URL too.
//
//  N4 Refusals. Empty input, a single label, a wildcard, a label that is
//     not letters, digits and hyphens, a label or host over its length, and
//     an IP are ErrInvalidDomain; nothing panics.
//     Authority: the Normalize doc and the invalid-domain problem's detail.
//
//  N5 Register. Blank input is no domain and no token; anything else is the
//     normalized host and a fresh 43-character URL-safe token, different on
//     every call.
//     Authority: the Register and NewToken docs.
//
// Model. A host is a list of labels; each label is plain ASCII, or one of a
// few Unicode labels with a known punycode form (from the IDNA examples, not
// computed by the idna package). The expected answer is the labels in
// lowercase ASCII, joined with dots.
//
// Limits:
//   - Unicode coverage is the label table, not all of IDNA2008: the idna
//     package owns that mapping.
//   - RecordName, RecordValue and Proves restate their code; no law here.

import (
	"errors"
	"strings"
	"testing"

	"IdentityX/gen/errs"
	"IdentityX/internal/features/domains"

	"pgregory.net/rapid"
)

// unicodeLabels are labels with a known ASCII form.
var unicodeLabels = map[string]string{
	"bücher":  "xn--bcher-kva",
	"münchen": "xn--mnchen-3ya",
	"straße":  "xn--strae-oqa",
	"例え":      "xn--r8jz45g",
	"テスト":     "xn--zckzah",
}

type label struct{ written, ascii string }

// asciiLabel draws a valid ASCII label of up to max characters: letters,
// digits and hyphens, no hyphen at either end or in the third and fourth
// places (reserved for xn--).
func asciiLabel(t *rapid.T, maxLen int, mustStartWithLetter bool, name string) label {
	n := rapid.IntRange(1, maxLen).Draw(t, name+"Len")
	b := make([]byte, n)
	for i := range b {
		switch {
		case i == 0 && mustStartWithLetter:
			b[i] = "abcdefghijklmnopqrstuvwxyz"[rapid.IntRange(0, 25).Draw(t, name+"C")]
		case i == 0 || i == n-1 || i == 2 || i == 3:
			b[i] = "abcdefghijklmnopqrstuvwxyz0123456789"[rapid.IntRange(0, 35).Draw(t, name+"C")]
		default:
			b[i] = "abcdefghijklmnopqrstuvwxyz0123456789-"[rapid.IntRange(0, 36).Draw(t, name+"C")]
		}
	}
	return label{written: string(b), ascii: string(b)}
}

// host draws a valid host: 2 to 4 labels, the last starting with a letter
// so it is never read as a number.
func host(t *rapid.T) []label {
	n := rapid.IntRange(2, 4).Draw(t, "labels")
	out := make([]label, n)
	for i := range out {
		last := i == n-1
		if rapid.IntRange(0, 4).Draw(t, "unicode") == 0 {
			u := rapid.SampledFrom([]string{"bücher", "münchen", "straße", "例え", "テスト"}).Draw(t, "unicodeLabel")
			if rapid.Bool().Draw(t, "writePunycode") {
				out[i] = label{written: unicodeLabels[u], ascii: unicodeLabels[u]}
			} else {
				out[i] = label{written: u, ascii: unicodeLabels[u]}
			}
			continue
		}
		out[i] = asciiLabel(t, 20, last, "label")
	}
	return out
}

func asciiOf(h []label) string {
	parts := make([]string, len(h))
	for i, l := range h {
		parts[i] = l.ascii
	}
	return strings.Join(parts, ".")
}

// dress writes h one of the ways N3 lists.
func dress(t *rapid.T, h []label) string {
	parts := make([]string, len(h))
	for i, l := range h {
		w := l.written
		if rapid.Bool().Draw(t, "upper") {
			w = strings.ToUpper(w)
		}
		parts[i] = w
	}
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			b.WriteString(rapid.SampledFrom([]string{".", ".", ".", "。", "．"}).Draw(t, "dot"))
		}
		b.WriteString(p)
	}
	s := b.String()
	if rapid.Bool().Draw(t, "trailingDot") {
		s += "."
	}
	scheme := rapid.SampledFrom([]string{"", "", "http://", "https://", "HTTPS://", "ftp://"}).Draw(t, "scheme")
	if scheme != "" && rapid.Bool().Draw(t, "userinfo") {
		s = rapid.SampledFrom([]string{"user@", "user:pw@"}).Draw(t, "user") + s
	}
	s = scheme + s
	s += rapid.SampledFrom([]string{"", "", ":443", ":8080", ":"}).Draw(t, "port")
	s += rapid.SampledFrom([]string{"", "", "/", "/login", "/a/b"}).Draw(t, "path")
	s += rapid.SampledFrom([]string{"", "", "?ref=x", "?a=1&b=2"}).Draw(t, "query")
	s += rapid.SampledFrom([]string{"", "", "#top"}).Draw(t, "fragment")
	pad := rapid.SampledFrom([]string{"", "", " ", "\t", "  "}).Draw(t, "pad")
	return pad + s + pad
}

// checkShape holds N2 on an accepted output.
func checkShape(t *rapid.T, in, out string) {
	if len(out) > 253 {
		t.Fatalf("N2: Normalize(%q) = %q, %d characters", in, out, len(out))
	}
	labels := strings.Split(out, ".")
	if len(labels) < 2 {
		t.Fatalf("N2: Normalize(%q) = %q, a single label", in, out)
	}
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			t.Fatalf("N2: Normalize(%q) = %q, label %q", in, out, l)
		}
		for _, c := range l {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				t.Fatalf("N2: Normalize(%q) = %q, character %q", in, out, c)
			}
		}
	}
	if numeric(labels[len(labels)-1]) {
		t.Fatalf("N2: Normalize(%q) = %q, which a browser reads as an IP", in, out)
	}
}

// numeric is the WHATWG "ends in a number" test on a last label.
func numeric(l string) bool {
	if strings.Trim(l, "0123456789") == "" {
		return true
	}
	if len(l) >= 2 && (l[:2] == "0x" || l[:2] == "0X") {
		return strings.Trim(l[2:], "0123456789abcdefABCDEF") == ""
	}
	return false
}

func refused(t *rapid.T, in, why string) {
	out, err := domains.Normalize(in)
	if !errors.Is(err, errs.ErrInvalidDomain) {
		t.Fatalf("N4: Normalize(%q) = %q, %v; want ErrInvalidDomain (%s)", in, out, err, why)
	}
}

func TestNormalizeOracle(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		switch rapid.IntRange(0, 5).Draw(t, "history") {
		case 0, 1: // N3, N1, N2: a valid host, written some way
			h := host(t)
			want := asciiOf(h)
			in := dress(t, h)
			got, err := domains.Normalize(in)
			if err != nil || got != want {
				t.Fatalf("N3: Normalize(%q) = %q, %v; want %q", in, got, err, want)
			}
			checkShape(t, in, got)
			again, err := domains.Normalize(got)
			if err != nil || again != got {
				t.Fatalf("N1: Normalize(%q) = %q, %v; want it unchanged", got, again, err)
			}
		case 2: // N4, N2: an IP in every spelling a browser reads, bare and as a URL
			for _, ip := range []string{
				"127.0.0.1", "127.1", "1.1", "0x7f.0.0.1", "127.000.000.001", "127.0.0.01", "999.999.999.999",
				"1.2.3", "10.0.0.1.", "[::1]", "::ffff:127.0.0.1", "example.0x1F", "example.123", "a.b.0X7F",
			} {
				refused(t, ip, "an IP")
				refused(t, "http://"+strings.TrimSuffix(ip, ".")+":8080/x", "an IP")
			}
			// A hex-looking label that isn't hex is a name.
			got, err := domains.Normalize("example.0xg1")
			if err != nil || got != "example.0xg1" {
				t.Fatalf("N3: Normalize(%q) = %q, %v; want it accepted", "example.0xg1", got, err)
			}
		case 3: // N4: invalid hosts
			h := asciiOf(host(t))
			bad := rapid.SampledFrom([]string{
				"", "   ", "localhost", "*." + h, "-a." + h, "a-." + h, "a.." + h, "under_score." + h,
				"a b." + h, strings.Repeat("a", 64) + "." + h, "ab--cd." + h,
				strings.Repeat("abcdefghi.", 25) + "comxy", // 255 characters
			}).Draw(t, "bad")
			refused(t, bad, "invalid")
		case 4: // N2 at the length edges: exactly 63 per label, exactly 253 in all
			l63 := strings.Repeat("a", 63)
			full := strings.Join([]string{l63, l63, l63, strings.Repeat("b", 61)}, ".")
			for _, in := range []string{l63 + ".example", full} {
				got, err := domains.Normalize(in)
				if err != nil || got != in {
					t.Fatalf("N2: Normalize(%q) = %q, %v; want it accepted as is", in, got, err)
				}
			}
			refused(t, full+"b", "254 characters")
		default: // N1, N2: random text; whatever is accepted is a clean, stable hostname
			in := rapid.OneOf(
				rapid.String(),
				rapid.StringOf(rapid.RuneFrom([]rune("abcXYZ09-._:/@?#[] üßÉ。．ｂ̈*0x"))),
			).Draw(t, "text")
			got, err := domains.Normalize(in)
			if err != nil {
				if !errors.Is(err, errs.ErrInvalidDomain) {
					t.Fatalf("N4: Normalize(%q) = %v; want ErrInvalidDomain when refused", in, err)
				}
				return
			}
			checkShape(t, in, got)
			again, err := domains.Normalize(got)
			if err != nil || again != got {
				t.Fatalf("N1: Normalize(%q) = %q, %v; want it unchanged", got, again, err)
			}
		}
	})
}

func TestRegisterOracle(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		if rapid.Bool().Draw(t, "blank") {
			blank := rapid.SampledFrom([]string{"", " ", "\t", " \n "}).Draw(t, "blankText")
			for _, raw := range []*string{nil, &blank} {
				d, tok, err := domains.Register(raw)
				if d != nil || tok != nil || err != nil {
					t.Fatalf("N5: Register(blank %q) = %v, %v, %v; want no domain", blank, d, tok, err)
				}
			}
			return
		}
		h := host(t)
		in := dress(t, h)
		d1, tok1, err1 := domains.Register(&in)
		_, tok2, err2 := domains.Register(&in)
		if err1 != nil || err2 != nil || d1 == nil || *d1 != asciiOf(h) {
			t.Fatalf("N5: Register(%q) = %v, %v; want %q", in, d1, err1, asciiOf(h))
		}
		for _, tok := range []*string{tok1, tok2} {
			if tok == nil || len(*tok) != 43 || strings.Trim(*tok, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
				t.Fatalf("N5: Register token %v, want 43 URL-safe characters", tok)
			}
		}
		if *tok1 == *tok2 {
			t.Fatalf("N5: two Registers gave the same token %q", *tok1)
		}
	})
}
