package app_test

import (
	"maps"
	"net/http"
	"strings"
	"testing"

	"Informd/internal/testsetup/api"
)

// What people send is checked by its type, however deep it is, and the answer
// says where the problem is.
func TestValuesOverHTTP(t *testing.T) {
	w := api.New(t)
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Form"}).ID()
	question := func(change api.Object) api.Object {
		q := api.Object{"key": "name", "title": "Name", "type": "text"}
		maps.Copy(q, change)
		return api.Object{"title": "Page", "questions": []api.Object{q}}
	}
	for field, page := range map[string]api.Object{
		"pages[0].title":                          {"questions": []any{}},
		"pages[0].questions[0].title":             question(api.Object{"title": strings.Repeat("a", 1001)}),
		"pages[0].questions[0].type":              question(api.Object{"type": "essay"}),
		"pages[0].questions[0].key":               question(api.Object{"key": "Full Name"}),
		"pages[0].questions[0].select":            question(api.Object{"type": "select"}),
		"pages[0].questions[0].select.options":    question(api.Object{"type": "select", "select": api.Object{"display": "list", "options": []any{}}}),
		"pages[0].questions[0].select.options[1]": question(api.Object{"type": "select", "select": api.Object{"display": "list", "options": []api.Object{{"id": "a", "label": "A"}, {"id": "a", "label": "B"}}}}),
		"pages[0].questions[0].scale":             question(api.Object{"type": "rating"}),
		"pages[0].questions[0].scale.min":         question(api.Object{"type": "rating", "scale": api.Object{"min": 0, "max": 5}}),
	} {
		answer := w.Call("PUT", form+"/draft", api.Object{"revision": 1, "pages": []api.Object{page}})
		answer.Problem(http.StatusBadRequest, "validation")
		if !strings.Contains(string(answer.Body), `"field":"`+field) {
			t.Errorf("the problem isn't at %s: %s", field, answer.Body)
		}
	}
	form = w.Form(api.Object{"key": "name"})
	w.Anyone("POST", form+"/responses", api.Object{"email": "nope", "answers": api.Object{}}).Problem(http.StatusBadRequest, "validation")
}
