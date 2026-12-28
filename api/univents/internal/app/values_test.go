package app

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	spec "univents"
	"univents/gen/problems"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/backendtest"
	"github.com/TrieOH/ts/kit/testdb"
)

// What people send is checked by its type, in every route.
func TestValuesOverHTTP(t *testing.T) {
	cfg := Config{AppURL: "https://events.test", HmacSecret: "secret", PayssageURL: "http://127.0.0.1:1"}
	cfg.APIURL, cfg.ClientIPHeader, cfg.DisableRateLimit, cfg.DebugMode = "http://univents.test", "none", true, true
	pool := testdb.Postgres(t, "../../db/migrations")
	handler := backendtest.Open(t, backend.App{
		Name: "univents", Spec: spec.OpenAPISpec, Operations: problems.Operations, Server: cfg.Server, Errors: problems.Mapper(nil), Build: Build(cfg),
	}, func(d *backend.Deps) {
		d.DB, d.IDX, d.Jobs = pool, backendtest.SignedInAs(t, uuid.New()), &backendtest.Jobs{}
	})
	send := func(method, path, body string, status int, contains string) string {
		t.Helper()
		return backendtest.Send(t, handler, method, path, body, status, contains)
	}
	event := "/events/" + backendtest.IDOf(t, send(http.MethodPost, "/events", `{"full_name":"SCTI","slug":"SCTI","contact_email":" Ana@X.dev "}`, http.StatusCreated, `"contact_email":"ana@x.dev"`))
	send(http.MethodPost, "/events", `{"full_name":"SCTI","slug":"a/b"}`, http.StatusBadRequest, `"field":"slug"`)
	send(http.MethodPost, "/events", `{"full_name":"SCTI","slug":"`+strings.Repeat("a", 33)+`"}`, http.StatusBadRequest, `"field":"slug"`)

	// The front sends back the storage key of the logo the event has.
	patch := func(logo string) string { return `{"full_name":"SCTI","slug":"SCTI","logo_url":` + logo + `}` }
	send(http.MethodPatch, event, patch(`"events/0195f3a1/logo/0195f3a1-scti.jpeg"`), http.StatusOK, `"logo_url":"events/0195f3a1/logo/0195f3a1-scti.jpeg"`)
	send(http.MethodPatch, event, patch(`"javascript:alert(1)"`), http.StatusBadRequest, `"field":"logo_url"`)
	send(http.MethodPatch, event, patch(`null`), http.StatusOK, `"logo_url":null`)

	edition := "/editions/" + backendtest.IDOf(t, send(http.MethodPost, event+"/editions",
		`{"name":"2026","slug":"SCTI-2026","starts_at":"2027-03-01T12:00:00Z","ends_at":"2027-03-02T12:00:00Z"}`, http.StatusCreated, ""))
	send(http.MethodPost, edition+"/ticket-types", `{"name":"VIP","access_level":-1,"price_cents":0}`, http.StatusBadRequest, `"field":"access_level"`)
	send(http.MethodPost, edition+"/ticket-types", `{"name":"VIP","access_level":0,"price_cents":-1}`, http.StatusBadRequest, `"field":"price_cents"`)
	send(http.MethodPost, edition+"/ticket-types", `{"name":"Free","access_level":0,"price_cents":0}`, http.StatusCreated, `"price_cents":0`)
	send(http.MethodPost, edition+"/products", `{"name":"Shirt","vendor_code":"a","variant_vendor_code":"ab","price":1}`, http.StatusBadRequest, `"field":"vendor_code"`)
	send(http.MethodPost, "/signature-requests/fulfill?token=x", `{"image_url":"javascript:alert(1)"}`, http.StatusBadRequest, `"field":"image_url"`)
}
