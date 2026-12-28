package app

import (
	"net/http"
	"testing"
	"uuid"

	spec "Informd"
	"Informd/gen/problems"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/backendtest"
	"github.com/TrieOH/ts/kit/testdb"
)

// What people send is checked by its type, in every route, and so is each item
// of a bulk edit.
func TestValuesOverHTTP(t *testing.T) {
	cfg := Config{}
	cfg.APIURL, cfg.ClientIPHeader, cfg.DisableRateLimit, cfg.DebugMode = "http://informd.test", "none", true, true
	pool := testdb.Postgres(t, "../../db/migrations")
	handler := backendtest.Open(t, backend.App{
		Name: "informd", Spec: spec.OpenAPISpec, Operations: problems.Operations, Server: cfg.Server, Errors: problems.Mapper(nil), Build: Build(cfg),
	}, func(d *backend.Deps) {
		d.DB, d.IDX = pool, backendtest.SignedInAs(t, uuid.New())
	})
	send := func(method, path, body string, status int, contains string) string {
		t.Helper()
		return backendtest.Send(t, handler, method, path, body, status, contains)
	}
	form := backendtest.IDOf(t, send(http.MethodPost, "/forms", `{"title":"Form"}`, http.StatusCreated, ""))
	steps := "/forms/" + form + "/steps"
	step := backendtest.IDOf(t, send(http.MethodPost, steps, `{"title":"Step","position_hint":1}`, http.StatusCreated, ""))

	send(http.MethodPost, steps, `{"title":"Step","position_hint":-1}`, http.StatusBadRequest, `"field":"position_hint"`)
	send(http.MethodPost, steps, `{"title":"Step"}`, http.StatusBadRequest, `"field":"position_hint"`)
	send(http.MethodPut, steps, `[{"id":"`+step+`","title":"Step","position_hint":1},{"id":"`+step+`","title":"","position_hint":-1}]`,
		http.StatusBadRequest, `"field":"[1].position_hint"`)
	send(http.MethodPut, steps, `[{"id":"`+step+`","title":"New","position_hint":2}]`, http.StatusNoContent, "")
	send(http.MethodPut, steps+"/"+step+"/fields", `[{"id":"`+step+`","key":"k","title":"T","type":"string","position_hint":-1}]`,
		http.StatusBadRequest, `"field":"[0].position_hint"`)
	send(http.MethodPost, "/forms/"+form+"/open", "", http.StatusOK, "")
	send(http.MethodPost, "/forms/"+form+"/responses", `{"email":"nope","answers":[]}`, http.StatusBadRequest, `"field":"email"`)
}
