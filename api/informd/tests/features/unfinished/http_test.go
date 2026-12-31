package unfinished_test

import (
	"net/http"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestSavingHalfway(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name", "required": true}, api.Object{"key": "age", "type": "integer"})
	page := w.Answerable(form).Pages[0]
	name, age := page.Questions[0].ID.String(), page.Questions[1].ID.String()
	path := form + "/unfinished"
	as := func(token string) http.Header { return http.Header{"X-Unfinished-Token": {token}} }

	// Half done, and not even right.
	var saved, again models.UnfinishedForm
	w.Anyone("GET", path, nil).Is(http.StatusNotFound)
	w.Anyone("PUT", path, api.Object{"answers": api.Object{age: "many", uuid.New().String(): "junk"}, "page_id": page.ID}).Into(http.StatusOK, &saved)
	if len(saved.Answers) != 1 || saved.Token == "" || *saved.PageID != page.ID {
		t.Fatalf("saved = %+v", saved)
	}
	w.Send("PUT", path, api.Object{"answers": api.Object{name: "Ana"}, "version": 1}, as(saved.Token)).Into(http.StatusOK, &again)
	if again.Token != saved.Token {
		t.Error("saving again made another")
	}
	w.Send("GET", path, nil, as(saved.Token+"x")).Is(http.StatusNotFound)

	// The form changes meanwhile, and they still finish the one they started.
	w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "other"})})
	w.Send("GET", path, nil, as(saved.Token)).Into(http.StatusOK, &again)
	if again.Version != 1 || len(again.Pages[0].Questions) != 2 || string(again.Answers[page.Questions[0].ID]) != `"Ana"` {
		t.Errorf("going on with %+v", again)
	}
	var none models.ResponsePage
	w.Call("GET", form+"/responses", nil).Into(http.StatusOK, &none)
	if len(none.Items) != 0 {
		t.Error("the owner sees what wasn't sent")
	}
	w.Send("POST", form+"/responses", api.Object{"version": 1, "answers": again.Answers}, as(saved.Token)).Is(http.StatusCreated)
	w.Send("GET", path, nil, as(saved.Token)).Is(http.StatusNotFound)
}

func TestSavingOnAnyDevice(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	name := w.Answerable(form).Pages[0].Questions[0].ID
	path := form + "/unfinished"
	ana, bia := uuid.NewV7(), uuid.NewV7()
	w.CallAs(ana, "PUT", path, api.Object{"answers": api.Object{name.String(): "A"}}).Is(http.StatusOK)
	w.CallAs(ana, "PUT", path, api.Object{"answers": api.Object{name.String(): "Ana"}}).Is(http.StatusOK)
	var saved models.UnfinishedForm
	w.CallAs(ana, "GET", path, nil).Into(http.StatusOK, &saved)
	if string(saved.Answers[name]) != `"Ana"` {
		t.Errorf("saved = %+v", saved.Answers)
	}
	w.CallAs(bia, "GET", path, nil).Is(http.StatusNotFound)
	w.CallAs(bia, "DELETE", path, nil).Is(http.StatusNoContent)
	w.CallAs(ana, "GET", path, nil).Is(http.StatusOK)

	_, err := w.Pool.Exec(t.Context(), `UPDATE unfinished SET saved_at = now() - interval '31 days'`)
	if err != nil {
		t.Fatal(err)
	}
	w.RunJob("unfinished.cleanup", nil)
	w.CallAs(ana, "GET", path, nil).Is(http.StatusNotFound)
}
