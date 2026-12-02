package netguard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestIsPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8":          true,
		"2606:4700::1111":  true,
		"127.0.0.1":        false,
		"::1":              false,
		"10.1.2.3":         false,
		"172.16.0.1":       false,
		"192.168.1.1":      false,
		"169.254.169.254":  false,
		"100.64.0.1":       false,
		"0.0.0.0":          false,
		"fc00::1":          false,
		"fe80::1":          false,
		"::ffff:127.0.0.1": false,
		"64:ff9b::a00:1":   false,
	} {
		if got := IsPublic(netip.MustParseAddr(addr)); got != want {
			t.Errorf("IsPublic(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestCheckURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://app.example.com/webhooks":             true,
		"https://8.8.8.8/hook":                         true,
		"http://app.example.com/webhooks":              false,
		"https://127.0.0.1:6062/debug/pprof/goroutine": false,
		"https://[::1]/hook":                           false,
		"https://169.254.169.254/latest/meta-data":     false,
		"https://localhost/hook":                       false,
		"https://api.localhost/hook":                   false,
		"https://metadata.google.internal/":            false,
		"https://intranet/hook":                        false,
		"https:///nohost":                              false,
	} {
		err := CheckURL(raw)
		if ok && err != nil {
			t.Errorf("CheckURL(%q) = %v, want nil", raw, err)
		}
		if !ok && !errors.Is(err, ErrNotPublic) {
			t.Errorf("CheckURL(%q) = %v, want ErrNotPublic", raw, err)
		}
	}
}

// The client must not reach a loopback server even when the URL got past
// CheckURL (e.g. a public name that resolves to 127.0.0.1).
func TestClientRefusesLoopback(t *testing.T) {
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("internal-secret-body"))
	}))
	defer internal.Close()

	resp, err := NewClient(5 * time.Second).R().SetContext(context.Background()).Post(internal.URL)
	if err == nil {
		t.Fatalf("reached %s: status %d body %q", internal.URL, resp.StatusCode(), resp.String())
	}
	if !errors.Is(err, ErrNotPublic) {
		t.Fatalf("err = %v, want ErrNotPublic", err)
	}
}
