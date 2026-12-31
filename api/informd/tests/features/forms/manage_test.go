package forms_test

import (
	"net/http"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestRenamingAndDuplicating(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}).Is(http.StatusCreated)
	member := w.Joined(form, "member")

	w.CallAs(member, "PATCH", form, api.Object{"title": "Theirs"}).Is(http.StatusForbidden)
	w.Call("PATCH", form, api.Object{"title": "Renamed"}).Is(http.StatusOK)
	if got := w.Answerable(form); got.Title != "Renamed" {
		t.Errorf("title = %s", got.Title)
	}

	// Whoever sees a personal form can copy it, and the copy is theirs.
	var copied models.Form
	w.CallAs(uuid.NewV7(), "POST", form+"/duplicate", api.Object{}).Is(http.StatusNotFound)
	w.CallAs(member, "POST", form+"/duplicate", api.Object{"title": "Copy"}).Into(http.StatusCreated, &copied)
	if copied.Title != "Copy" || *copied.OwnerID != member || copied.Version != nil || copied.Status != models.FormStatusDraft {
		t.Errorf("copy = %+v", copied)
	}
	path := "/forms/" + copied.ID.String()
	w.Call("GET", path, nil).Is(http.StatusNotFound)
	var draft models.Draft
	w.CallAs(member, "GET", path+"/draft", nil).Into(http.StatusOK, &draft)
	if len(draft.Pages) != 1 || draft.Pages[0].Questions[0].Key != "name" {
		t.Errorf("draft = %+v", draft)
	}
	var responses models.ResponsePage
	w.CallAs(member, "GET", path+"/responses", nil).Into(http.StatusOK, &responses)
	if len(responses.Items) != 0 {
		t.Error("the responses were copied too")
	}

	w.Call("POST", form+"/unarchive", nil).Problem(http.StatusConflict, "wrong-form-status")
	w.Call("POST", form+"/close", nil).Is(http.StatusOK)
	w.Call("POST", form+"/archive", nil).Is(http.StatusOK)
	w.Call("POST", form+"/unarchive", nil).Is(http.StatusOK)
	w.Call("POST", form+"/open", nil).Is(http.StatusOK)
}
