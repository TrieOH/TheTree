package app_test

import (
	"net/http"
	"testing"

	"Informd/internal/testsetup/api"
)

// What people send is checked by its type, in every route, and so is each item
// of a bulk edit.
func TestValuesOverHTTP(t *testing.T) {
	w := api.New(t)
	form := w.Call("POST", "/forms", api.Object{"title": "Form"}).ID()
	steps := "/forms/" + form + "/steps"
	step := w.Call("POST", steps, api.Object{"title": "Step", "position_hint": 1}).ID()

	w.Call("POST", steps, api.Object{"title": "Step", "position_hint": -1}).Problem(http.StatusBadRequest, "validation")
	w.Call("POST", steps, api.Object{"title": "Step"}).Problem(http.StatusBadRequest, "validation")
	good := api.Object{"id": step, "title": "New", "position_hint": 2}
	w.Call("PUT", steps, []api.Object{good, {"id": step, "title": "", "position_hint": -1}}).Problem(http.StatusBadRequest, "validation")
	w.Call("PUT", steps, []api.Object{good}).Is(http.StatusNoContent)
	w.Call("PUT", steps+"/"+step+"/fields", []api.Object{{"id": step, "key": "k", "title": "T", "type": "string", "position_hint": -1}}).
		Problem(http.StatusBadRequest, "validation")
	w.Call("POST", "/forms/"+form+"/open", nil).Is(http.StatusOK)
	w.Anyone("POST", "/forms/"+form+"/responses", api.Object{"email": "nope", "answers": []any{}}).Problem(http.StatusBadRequest, "validation")
}
