package audit

import (
	"strings"
	"testing"
)

func TestOnlyAllowedValuesAreKept(t *testing.T) {
	entry, err := entryOf(t.Context(), Event{After: Fields{
		"fee_bps": 100, "name": "Maria da Silva 123.456.789-09", "client_secret": "s3cret", "email": "ada@example.com", "role": nil,
		"event_types": []string{"payment.approved"},
	}}, false)
	if err != nil {
		t.Fatal(err)
	}
	got := string(*entry.After)
	for _, bad := range []string{"123.456", "s3cret", "ada@"} {
		if strings.Contains(got, bad) {
			t.Errorf("%s has %q in it", got, bad)
		}
	}
	for _, want := range []string{`"fee_bps":100`, `"client_secret":"[redacted]"`, `"role":null`, `"event_types":["payment.approved"]`} {
		if !strings.Contains(got, want) {
			t.Errorf("%s misses %s", got, want)
		}
	}
	for _, name := range allowed {
		for _, word := range []string{"secret", "token", "password", "email", "document", "cpf", "card_number", "key"} {
			if strings.Contains(name, word) {
				t.Errorf("%q is allowed", name)
			}
		}
	}
}

func TestAddress(t *testing.T) {
	for raw, want := range map[string]string{
		"203.0.113.7": "203.0.113.7", "203.0.113.7:4312": "203.0.113.7", "[2001:db8::1]:80": "2001:db8::1", "nonsense": "", "2a06:98c0:3600::103": "",
	} {
		if got := address(raw); got != want {
			t.Errorf("address(%q) = %q, want %q", raw, got, want)
		}
	}
}
