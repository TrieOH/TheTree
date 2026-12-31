package forms_test

import (
	"net/http"
	"strings"
	"testing"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestDraftsAndVersions(t *testing.T) {
	w := api.New(t)
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Feedback"}).ID()
	w.Call("POST", form+"/publish", nil).Problem(http.StatusConflict, "nothing-to-ask")
	w.Anyone("GET", form+"/answerable", nil).Problem(http.StatusConflict, "form-not-open")

	first := w.Publish(form, api.Object{"title": "One", "questions": api.Questions(api.Object{"key": "name"}, api.Object{"key": "course"})})
	w.Call("POST", form+"/publish", nil).Problem(http.StatusConflict, "nothing-changed")
	shown := w.Answerable(form)
	name, course := shown.Pages[0].Questions[0], shown.Pages[0].Questions[1]
	if shown.Version != 1 || name.Key != "name" || name.ID != first.Pages[0].Questions[0].ID {
		t.Fatalf("shown = %+v", shown)
	}

	// Two people had it open: the second to save is told so.
	old := api.Object{"revision": first.Revision - 1, "pages": []any{}}
	w.Call("PUT", form+"/draft", old).Problem(http.StatusConflict, "draft-changed")

	// Someone answers, and then the course goes and the name changes.
	var response models.Response
	w.Anyone("POST", form+"/responses", api.Object{"version": 1, "answers": api.Object{name.ID.String(): "Ana", course.ID.String(): "CS"}}).
		Into(http.StatusCreated, &response)
	page := api.Object{"id": shown.Pages[0].ID, "title": "One", "questions": api.Questions(api.Object{"id": name.ID, "key": "name", "title": "Full name"})}
	w.Save(form, page)
	if got := w.Answerable(form); len(got.Pages[0].Questions) != 2 {
		t.Error("a draft shows before it's published")
	}
	w.Call("POST", form+"/publish", nil).Is(http.StatusOK)
	if got := w.Answerable(form); got.Version != 2 || got.Pages[0].Questions[0].Title != "Full name" || got.Pages[0].Questions[0].ID != name.ID {
		t.Errorf("shown = %+v, want version 2 with the same question", got)
	}
	var list models.ResponsePage
	w.Call("GET", form+"/responses", nil).Into(http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Version != 1 || string(list.Items[0].Answers[course.ID]) != `"CS"` {
		t.Errorf("responses = %+v, want the first one as it was", list.Items)
	}
	var before models.FormVersion
	w.Call("GET", form+"/versions/1", nil).Into(http.StatusOK, &before)
	if len(before.Definition.Pages[0].Questions) != 2 || *before.PublishedBy != w.Owner.ID {
		t.Errorf("version 1 = %+v", before)
	}
	w.Call("GET", form+"/versions/3", nil).Is(http.StatusNotFound)

	// The same question can't turn into another kind, not even versions later.
	page["questions"] = api.Questions(api.Object{"id": course.ID, "key": "course", "type": "integer"})
	w.Save(form, page)
	answer := w.Call("POST", form+"/publish", nil)
	answer.Problem(http.StatusBadRequest, "validation")
	if !strings.Contains(string(answer.Body), "pages[0].questions[0].type") {
		t.Errorf("the problem isn't at the question: %s", answer.Body)
	}
	_, err := w.DB.Pool.Exec(t.Context(), `UPDATE form_versions SET definition = '{}'`)
	if err == nil {
		t.Error("a published version changed")
	}
}

func TestStatus(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	member := w.Joined(form, "member")
	answer := func() api.Answer { return w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}) }

	w.CallAs(member, "POST", form+"/close", nil).Is(http.StatusForbidden)
	w.CallAs(member, "PUT", form+"/draft", api.Object{"revision": 2, "pages": []any{}}).Is(http.StatusForbidden)
	w.Call("POST", form+"/open", nil).Problem(http.StatusConflict, "wrong-form-status")
	w.Call("POST", form+"/archive", nil).Problem(http.StatusConflict, "wrong-form-status")
	answer().Is(http.StatusCreated)
	w.Call("POST", form+"/close", nil).Is(http.StatusOK)
	answer().Problem(http.StatusConflict, "form-not-open")

	// Publishing doesn't open what was closed.
	w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(api.Object{"key": "other"})})
	answer().Problem(http.StatusConflict, "form-not-open")
	w.Call("POST", form+"/open", nil).Is(http.StatusOK)
	answer().Is(http.StatusCreated)
	w.Call("POST", form+"/close", nil).Is(http.StatusOK)
	w.Call("POST", form+"/archive", nil).Is(http.StatusOK)
	w.Call("POST", form+"/publish", nil).Problem(http.StatusConflict, "wrong-form-status")
}
