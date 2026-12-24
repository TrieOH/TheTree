package reports

import (
	"slices"
	"testing"
)

func TestWithParents(t *testing.T) {
	for host, want := range map[string][]string{
		"example.com":          {"example.com"},
		"www.shop.example.com": {"www.shop.example.com", "shop.example.com", "example.com"},
	} {
		if got := withParents(host); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", host, got, want)
		}
	}
}
