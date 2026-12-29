package forms_test

import (
	"net/http"
	"net/url"
	"testing"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestPrefilledLinksAndHiddenFields(t *testing.T) {
	w := api.New(t)
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Feedback"}).ID()
	w.Call("POST", form+"/prefill", api.Object{}).Is(http.StatusNotFound)
	pages := []api.Object{{"title": "Page", "questions": api.Questions(api.Object{"key": "name", "required": true}, api.Object{"key": "age", "type": "integer"})}}
	put := func(hidden ...string) api.Answer {
		var draft models.Draft
		w.Call("GET", form+"/draft", nil).Into(http.StatusOK, &draft)
		fields := make([]api.Object, 0, len(hidden))
		for _, key := range hidden {
			fields = append(fields, api.Object{"key": key})
		}
		return w.Call("PUT", form+"/draft", api.Object{"revision": draft.Revision, "pages": pages, "hidden": fields})
	}
	put("name").Problem(http.StatusBadRequest, "validation")
	put("source").Is(http.StatusOK)
	w.Call("POST", form+"/publish", nil).Is(http.StatusOK)
	questions := w.Answerable(form).Pages[0].Questions
	name, age := questions[0].ID.String(), questions[1].ID.String()

	w.Call("POST", form+"/prefill", api.Object{"answers": api.Object{age: "old"}}).Problem(http.StatusBadRequest, "validation")
	var link models.PrefilledLink
	w.Call("POST", form+"/prefill", api.Object{"answers": api.Object{age: 20}, "hidden": api.Object{"source": "poster", "x": "y"}}).Into(http.StatusOK, &link)
	address, err := url.Parse(link.URL)
	if err != nil || address.Query().Encode() != "age=20&source=poster" {
		t.Errorf("link = %s (%v)", link.URL, err)
	}

	var got models.Response
	w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{name: "Ana"}, "hidden": api.Object{"source": " poster ", "utm": "x"}}).Into(http.StatusCreated, &got)
	if len(got.Hidden) != 1 || got.Hidden["source"] != "poster" {
		t.Errorf("hidden = %v", got.Hidden)
	}
	other := w.Form(api.Object{"key": "a"})
	w.Call("PUT", other+"/settings", api.Object{"audience": "anyone", "anonymous": true}).Is(http.StatusOK)
	var draft models.Draft
	w.Call("GET", other+"/draft", nil).Into(http.StatusOK, &draft)
	draft.Hidden = []models.HiddenField{{Key: "who"}}
	w.Call("PUT", other+"/draft", draft).Is(http.StatusOK)
	w.Call("POST", other+"/publish", nil).Problem(http.StatusBadRequest, "validation")
}
