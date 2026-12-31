package app_test

import (
	"net/http"
	"strings"
	"testing"

	"univents/internal/testsetup/api"
)

// What people send is checked by its type, in every route.
func TestValuesOverHTTP(t *testing.T) {
	f := api.New(t)
	ana := f.Person()
	send := func(method, path, body string, status int, contains string) api.Answer {
		t.Helper()
		answer := ana.Call(method, path, body)
		answer.Is(status)
		if !strings.Contains(string(answer.Body), contains) {
			t.Errorf("%s %s %s: %s, want %s", method, path, body, answer.Body, contains)
		}
		return answer
	}
	event := "/events/" + send(http.MethodPost, "/events", `{"full_name":"SCTI","slug":"SCTI","contact_email":" Ana@X.dev "}`, http.StatusCreated, `"contact_email":"ana@x.dev"`).ID()
	send(http.MethodPost, "/events", `{"full_name":"SCTI","slug":"a/b"}`, http.StatusBadRequest, `"field":"slug"`)
	send(http.MethodPost, "/events", `{"full_name":"SCTI","slug":"`+strings.Repeat("a", 33)+`"}`, http.StatusBadRequest, `"field":"slug"`)

	// The front sends back the storage key of the logo the event has.
	patch := func(logo string) string { return `{"full_name":"SCTI","slug":"SCTI","logo_url":` + logo + `}` }
	send(http.MethodPatch, event, patch(`"events/0195f3a1/logo/0195f3a1-scti.jpeg"`), http.StatusOK, `"logo_url":"events/0195f3a1/logo/0195f3a1-scti.jpeg"`)
	send(http.MethodPatch, event, patch(`"javascript:alert(1)"`), http.StatusBadRequest, `"field":"logo_url"`)
	send(http.MethodPatch, event, patch(`null`), http.StatusOK, `"logo_url":null`)

	edition := "/editions/" + send(http.MethodPost, event+"/editions",
		`{"name":"2026","slug":"SCTI-2026","starts_at":"2027-03-01T12:00:00Z","ends_at":"2027-03-02T12:00:00Z"}`, http.StatusCreated, "").ID()
	send(http.MethodPost, edition+"/ticket-types", `{"name":"VIP","access_level":-1,"price_cents":0}`, http.StatusBadRequest, `"field":"access_level"`)
	send(http.MethodPost, edition+"/ticket-types", `{"name":"VIP","access_level":0,"price_cents":-1}`, http.StatusBadRequest, `"field":"price_cents"`)
	send(http.MethodPost, edition+"/ticket-types", `{"name":"Free","access_level":0,"price_cents":0}`, http.StatusCreated, `"price_cents":0`)
	send(http.MethodPost, edition+"/products", `{"name":"Shirt","vendor_code":"a","variant_vendor_code":"ab","price":1}`, http.StatusBadRequest, `"field":"vendor_code"`)
	send(http.MethodPost, "/signature-requests/fulfill?token=x", `{"image_url":"javascript:alert(1)"}`, http.StatusBadRequest, `"field":"image_url"`)
}
