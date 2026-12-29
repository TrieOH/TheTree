package responses_test

import (
	"net/http"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestChangingAnswers(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name", "required": true})
	name := w.Answerable(form).Pages[0].Questions[0].ID
	path := form + "/my-response"
	answers := func(value string) api.Object { return api.Object{"answers": api.Object{name.String(): value}} }

	var sent models.SentResponse
	w.Anyone("POST", form+"/responses", answers("Ana")).Into(http.StatusCreated, &sent)
	w.Anyone("POST", form+"/responses", answers("Bia")).Is(http.StatusCreated)
	token := http.Header{"X-Response-Token": {sent.Token}}
	w.Send("PUT", path, answers("Ana Maria"), token).Problem(http.StatusForbidden, "not-editable")
	w.Call("PUT", form+"/settings", api.Object{"audience": "anyone", "editable": true}).Is(http.StatusOK)

	w.Anyone("GET", path, nil).Is(http.StatusNotFound)
	w.Send("GET", path, nil, http.Header{"X-Response-Token": {sent.ID.String()}}).Is(http.StatusNotFound)
	// A new version doesn't change what they answered.
	w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "other"})})
	var mine models.MyResponse
	w.Send("GET", path, nil, token).Into(http.StatusOK, &mine)
	if mine.Version != 1 || mine.Asked.Pages[0].Questions[0].ID != name {
		t.Errorf("mine = %+v", mine)
	}
	w.Send("PUT", path, answers(" "), token).Problem(http.StatusBadRequest, "validation")
	w.Send("PUT", path, answers("Ana Maria"), token).Into(http.StatusOK, &sent)
	if string(sent.Answers[name]) != `"Ana Maria"` || sent.EditedAt == nil {
		t.Errorf("edited = %+v", sent)
	}

	// Whoever is signed in needs no token, and only reaches their own.
	ana := uuid.NewV7()
	w.CallAs(ana, "GET", path, nil).Is(http.StatusNotFound)
	w.CallAs(ana, "POST", form+"/responses", api.Object{"answers": api.Object{}}).Is(http.StatusCreated)
	w.CallAs(ana, "GET", path, nil).Is(http.StatusOK)
	w.Call("POST", form+"/close", nil).Is(http.StatusOK)
	w.CallAs(ana, "PUT", path, api.Object{"answers": api.Object{}}).Problem(http.StatusConflict, "form-not-open")
}
