package responses_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestSendingAnswers(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name", "required": true}, api.Object{"key": "age", "type": "integer", "limits": api.Object{"min": 18}})
	page := w.Answerable(form).Pages[0]
	name, age := page.Questions[0].ID.String(), page.Questions[1].ID.String()
	send := func(answers api.Object, more api.Object) api.Answer {
		body := api.Object{"answers": answers}
		maps.Copy(body, more)
		return w.Anyone("POST", form+"/responses", body)
	}

	wrong := send(api.Object{age: 17}, nil)
	wrong.Problem(http.StatusBadRequest, "validation")
	for _, id := range []string{name, age} {
		if !strings.Contains(string(wrong.Body), `"field":"answers.`+id) {
			t.Errorf("no problem at %s: %s", id, wrong.Body)
		}
	}
	send(api.Object{name: "Ana"}, api.Object{"version": 9}).Is(http.StatusNotFound)

	// The same key is the same response, unless the answers changed.
	key := api.Object{"idempotency_key": "the-response-of-ana"}
	first, again := send(api.Object{name: "Ana"}, key).ID(), send(api.Object{name: " Ana "}, key).ID()
	if first != again {
		t.Error("a retry saved another response")
	}
	send(api.Object{name: "Bia"}, key).Problem(http.StatusConflict, "idempotency-key-used")
	send(api.Object{name: "Bia"}, nil).Is(http.StatusCreated)
	var saved models.ResponsePage
	w.Call("GET", form+"/responses", nil).Into(http.StatusOK, &saved)
	if len(saved.Items) != 2 {
		t.Errorf("%d responses, want 2", len(saved.Items))
	}
}

// How an app with its own design goes from page to page.
func TestCheckingOnTheWay(t *testing.T) {
	w := api.New(t)
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Feedback"}).ID()
	pages := []api.Object{
		{"title": "1", "questions": api.Questions(api.Object{"key": "student", "type": "boolean", "required": true})},
		{"title": "2", "questions": api.Questions(api.Object{"key": "course", "required": true})},
		{"title": "3", "questions": api.Questions(api.Object{"key": "job", "required": true})},
	}
	draft := w.Save(form, pages...)
	student := draft.Pages[0].Questions[0].ID
	draft.Pages[0].Paths = []models.Path{{
		When: models.Condition{QuestionID: student, Op: models.OpIs, Values: []json.RawMessage{json.RawMessage("false")}},
		GoTo: models.Destination{PageID: &draft.Pages[2].ID},
	}}
	draft.Pages[1].Next = &models.Destination{End: true}
	w.Call("PUT", form+"/draft", draft).Is(http.StatusOK)

	check := func(at string, page int, answers api.Object) (got models.AnswerCheck) {
		w.Call("POST", form+at, api.Object{"answers": answers, "page_id": draft.Pages[page].ID}).Into(http.StatusOK, &got)
		return got
	}
	w.Anyone("POST", form+"/check", api.Object{"answers": api.Object{}}).Problem(http.StatusConflict, "form-not-open")
	if got := check("/draft/check", 0, api.Object{}); len(got.Problems) != 1 {
		t.Errorf("trying the draft: %+v", got)
	}
	w.Call("POST", form+"/publish", nil).Is(http.StatusOK)

	if got := check("/check", 0, api.Object{}); len(got.Problems) != 1 || got.Problems[0].Field != "answers."+student.String() {
		t.Errorf("an empty first page: %+v, want only its own problem", got)
	}
	if got := check("/check", 0, api.Object{student.String(): false}); len(got.Problems) != 0 || got.NextPageID == nil || *got.NextPageID != draft.Pages[2].ID {
		t.Errorf("not a student: %+v, want page 3 next", got)
	}
	if got := check("/check", 2, api.Object{student.String(): false}); len(got.Problems) != 1 || got.NextPageID != nil || len(got.PageIDs) != 2 {
		t.Errorf("on page 3: %+v, want its problem and the end", got)
	}
	var none models.ResponsePage
	w.Call("GET", form+"/responses", nil).Into(http.StatusOK, &none)
	if len(none.Items) != 0 {
		t.Error("checking saved something")
	}
}

func TestLimitOfResponses(t *testing.T) {
	w := api.New(t)
	form, other := w.Form(api.Object{"key": "name"}), w.Form(api.Object{"key": "name"})
	refused := false
	for range 400 {
		if w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}, "version": 9}).Status == http.StatusTooManyRequests {
			refused = true
			break
		}
	}
	if !refused {
		t.Error("a script can send without end")
	}
	w.Anyone("POST", other+"/responses", api.Object{"answers": api.Object{}}).Is(http.StatusCreated)
}
