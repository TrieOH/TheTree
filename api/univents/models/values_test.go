package models_test

import (
	"encoding/json"
	"strings"
	"testing"

	"univents/models"

	"github.com/TrieOH/ts/kit/validator"
)

func check[T comparable](t *testing.T, cases map[T]bool) {
	t.Helper()
	for v, want := range cases {
		if (validator.Validate(&struct{ V *T }{&v}) == nil) != want {
			t.Errorf("%v: want taken=%v", v, want)
		}
	}
}

func TestValues(t *testing.T) {
	check(t, map[models.Slug]bool{
		"SCTI": true, "PE": true, "SCTI-2026": true, "my_event": true, models.Slug(strings.Repeat("a", 32)): true,
		"": false, "a": false, "-ab": false, "ab-": false, "a b": false, "a/b": false, "a?b": false, "ação": false, models.Slug(strings.Repeat("a", 33)): false,
	})
	check(t, map[models.VendorCode]bool{"ab": true, "SKU 1/b": true, "": false, "a": false, models.VendorCode(strings.Repeat("a", 256)): false})
	check(t, map[models.Cents]bool{0: true, 15000: true, -1: false})
	check(t, map[models.AccessLevel]bool{0: true, 3: true, -1: false})
}

// The front sends back the storage key of the picture an event already has.
func TestAPatchTakesAnUploadedImage(t *testing.T) {
	for body, want := range map[string]bool{
		`{"full_name":"SCTI","slug":"SCTI","logo_url":"events/0195f3a1/logo/0195f3a1-scti.jpeg"}`: true,
		`{"full_name":"SCTI","slug":"SCTI","logo_url":"https://cdn.x.dev/a.png"}`:                 true,
		`{"full_name":"SCTI","slug":"SCTI","logo_url":null}`:                                      true,
		`{"full_name":"SCTI","slug":"SCTI","logo_url":"javascript:alert(1)"}`:                     false,
	} {
		var in models.PatchEventInput
		err := json.Unmarshal([]byte(body), &in)
		if err != nil {
			t.Fatal(err)
		}
		if (validator.Validate(&in) == nil) != want {
			t.Errorf("%s: want taken=%v", body, want)
		}
	}
}
