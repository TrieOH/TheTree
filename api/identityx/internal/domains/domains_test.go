package domains

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"IdentityX/errs"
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

func TestRegisterEmptyIsNoDomain(t *testing.T) {
	blank := new("  ")
	for _, in := range []*string{nil, blank} {
		d, tok, err := Register(in)
		if d != nil || tok != nil || err != nil {
			t.Fatalf("Register(%v) = %v, %v, %v; want nils", in, d, tok, err)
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

func doh(t *testing.T, status int, body string) *DoH {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("type") != "TXT" || r.Header.Get("Accept") != "application/dns-json" {
			t.Errorf("unexpected request %s", r.URL)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return NewDoH(srv.URL)
}

func TestDoHLookupTXT(t *testing.T) {
	r := doh(t, 200, `{"Status":0,"Answer":[{"type":5,"data":"x."},{"type":16,"data":"\"idx-verify=abc\""}]}`)
	got, err := r.LookupTXT(context.Background(), "_identityx-challenge.a.example")
	if err != nil || len(got) != 1 || got[0] != "idx-verify=abc" {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestDoHMissingIsNotAnError(t *testing.T) {
	for _, body := range []string{`{"Status":3}`, `{"Status":0}`} {
		got, err := doh(t, 200, body).LookupTXT(context.Background(), "x.example")
		if err != nil || len(got) != 0 {
			t.Fatalf("%s: got %v, %v", body, got, err)
		}
	}
}

func TestDoHNoAnswerIsLookupFailed(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
	}{{200, `{"Status":2}`}, {500, ``}, {200, `not json`}} {
		_, err := doh(t, c.status, c.body).LookupTXT(context.Background(), "x.example")
		if !errors.Is(err, ErrLookupFailed) {
			t.Fatalf("%d %s: err = %v; want ErrLookupFailed", c.status, c.body, err)
		}
	}
}
