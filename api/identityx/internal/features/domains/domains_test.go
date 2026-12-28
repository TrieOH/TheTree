package domains

import (
	"errors"
	"testing"

	"IdentityX/gen/errs"
)

func TestNormalize(t *testing.T) {
	ok := map[string]string{
		"payssage.trieoh.com": "payssage.trieoh.com",
		//nolint:gocritic // the surrounding whitespace is the case under test
		"  Payssage.TrieOH.com. ":               "payssage.trieoh.com",
		"https://dev.payssage.trieoh.com/login": "dev.payssage.trieoh.com",
		"http://univents.com.br:8080":           "univents.com.br",
		"univents.com.br/path":                  "univents.com.br",
		"app.example.com:443":                   "app.example.com",
		"bücher.example":                        "xn--bcher-kva.example",
		"a-b.c-d.example":                       "a-b.c-d.example",
	}
	for in, want := range ok {
		got, err := Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	bad := []string{"", "localhost", "127.0.0.1", "https://[::1]/", "*.example.com", "-a.example.com", "a..example.com", "under_score.example.com"}
	for _, in := range bad {
		_, err := Normalize(in)
		if !errors.Is(err, errs.ErrInvalidDomain) {
			t.Errorf("Normalize(%q) err = %v; want ErrInvalidDomain", in, err)
		}
	}
}

func TestProves(t *testing.T) {
	if !Proves([]string{"v=spf1 -all", "idx-verify=abc"}, "abc") {
		t.Fatal("record present but not proven")
	}
	if Proves([]string{"idx-verify=abcd"}, "abc") {
		t.Fatal("different token proved")
	}
}

func TestJoinTXT(t *testing.T) {
	cases := map[string]string{
		`"idx-verify=abc"`:    "idx-verify=abc",
		`"idx-verify=" "abc"`: "idx-verify=abc",
		`"with \"quote\""`:    `with "quote"`,
		`idx-verify=unquoted`: "idx-verify=unquoted",
	}
	for in, want := range cases {
		if got := joinTXT(in); got != want {
			t.Errorf("joinTXT(%q) = %q; want %q", in, got, want)
		}
	}
}
