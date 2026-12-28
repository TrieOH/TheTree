package forms_test

import (
	"net/http"
	"strings"
	"testing"

	"Informd/internal/testsetup/api"
)

func TestPublishingPaths(t *testing.T) {
	w := api.New(t)
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Feedback"}).ID()
	pages := []api.Object{
		{"title": "1", "questions": api.Questions(api.Object{"key": "student", "type": "boolean"})},
		{"title": "2", "questions": []any{}},
		{"title": "3", "questions": []any{}},
	}
	draft := w.Save(form, pages...)

	// A draft can be saved half done: only publishing needs the paths to work.
	pages[0]["id"], pages[1]["id"], pages[2]["id"] = draft.Pages[0].ID, draft.Pages[1].ID, draft.Pages[2].ID
	pages[0]["questions"] = draft.Pages[0].Questions
	pages[0]["next"] = api.Object{"page_id": draft.Pages[2].ID}
	w.Save(form, pages...)
	answer := w.Call("POST", form+"/publish", nil)
	answer.Problem(http.StatusBadRequest, "validation")
	if !strings.Contains(string(answer.Body), `"field":"pages[1]"`) {
		t.Errorf("the problem isn't at the page nobody reaches: %s", answer.Body)
	}

	pages[0]["paths"] = []api.Object{{
		"when":  api.Object{"question_id": draft.Pages[0].Questions[0].ID, "op": "is", "values": []any{true}},
		"go_to": api.Object{"page_id": draft.Pages[1].ID},
	}}
	pages[1]["next"] = api.Object{"end": true}
	w.Publish(form, pages...)
	shown := w.Answerable(form)
	if len(shown.Pages[0].Paths) != 1 || !shown.Pages[1].Next.End {
		t.Errorf("whoever answers doesn't see the paths: %+v", shown.Pages)
	}
}
