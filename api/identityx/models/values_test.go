package models_test

import (
	"strings"
	"testing"

	"IdentityX/models"

	"github.com/TrieOH/ts/kit/validator"
)

func takes(v any) bool { return validator.Validate(v) == nil }

func TestHandle(t *testing.T) {
	type in struct{ H *models.Handle }
	for h, want := range map[models.Handle]bool{
		"ab": true, "trieoh-labs": true, "jane_doe": true, models.Handle(strings.Repeat("a", 39)): true,
		"": false, "a": false, "-ab": false, "Jane": false, "a b": false, models.Handle(strings.Repeat("a", 40)): false,
		"admin": false, "well-known": false, // reserved
	} {
		if takes(&in{&h}) != want {
			t.Errorf("%q: want taken=%v", h, want)
		}
	}
}

func TestBrandSlug(t *testing.T) {
	type in struct{ B *models.BrandSlug }
	for b, want := range map[models.BrandSlug]bool{
		"payssage": true, "abc": true, models.BrandSlug(strings.Repeat("a", 32)): true,
		"": false, "ab": false, "Pay": false, "pay-me": false, "pay2": false, "ação": false, models.BrandSlug(strings.Repeat("a", 33)): false,
	} {
		if takes(&in{&b}) != want {
			t.Errorf("%q: want taken=%v", b, want)
		}
	}
}
