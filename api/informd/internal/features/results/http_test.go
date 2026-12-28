package results_test

import (
	"encoding/csv"
	"net/http"
	"slices"
	"strings"
	"testing"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func option(id, label string) api.Object { return api.Object{"id": id, "label": label} }

// A form with two versions, and responses to both.
func answered(t *testing.T) (w *api.API, form string) {
	t.Helper()
	w = api.New(t)
	form = "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Feedback"}).ID()
	likes := func(options ...api.Object) api.Object {
		return api.Object{"key": "likes", "type": "select", "select": api.Object{"multiple": true, "display": "list", "allow_other": true, "options": options}}
	}
	draft := w.Publish(form, api.Object{"title": "Page", "questions": api.Questions(
		api.Object{"key": "name"}, api.Object{"key": "old"}, likes(option("ai", "AI"), option("web", "Web")), api.Object{"key": "stars", "type": "rating", "scale": api.Object{"min": 1, "max": 5}},
		api.Object{"key": "delta", "type": "integer"},
	)})
	q := draft.Pages[0].Questions
	id := func(i int) string { return q[i].ID.String() }
	send := func(answers api.Object) {
		t.Helper()
		w.Anyone("POST", form+"/responses", api.Object{"answers": answers}).Is(http.StatusCreated)
	}
	send(api.Object{id(0): "=1+1", id(1): "gone", id(2): []any{"ai", "web"}, id(3): 5, id(4): -5})

	// The next version drops a question and an option, and renames another.
	question := func(i int, q api.Object) api.Object { q["id"] = id(i); return q }
	w.Publish(form, api.Object{"id": draft.Pages[0].ID, "title": "Page", "questions": api.Questions(
		question(0, api.Object{"key": "name", "title": "Your name"}), question(2, likes(option("web", "The web"))),
		question(3, api.Object{"key": "stars", "type": "rating", "scale": api.Object{"min": 1, "max": 5}}), question(4, api.Object{"key": "delta", "type": "integer"}),
	)})
	send(api.Object{id(0): "José", id(2): []any{"web", api.Object{"other": "Games"}}, id(3): 2})
	return w, form
}

func TestResults(t *testing.T) {
	w, form := answered(t)
	var got models.FormResults
	w.CallAs(w.Joined(form, models.RoleMember), "GET", form+"/results", nil).Into(http.StatusOK, &got)
	if got.Responses != 2 || got.FirstAt == nil || got.LastAt == nil || got.LastAt.Before(*got.FirstAt) || len(got.Days) == 0 {
		t.Errorf("results = %+v", got)
	}
	keys := make([]string, 0, 5)
	for _, q := range got.Questions {
		keys = append(keys, q.Key)
	}
	if !slices.Equal(keys, []string{"name", "likes", "stars", "delta", "old"}) || !got.Questions[4].Removed || got.Questions[4].Answered != 1 {
		t.Fatalf("questions = %+v", got.Questions)
	}
	name, likes, stars := got.Questions[0], got.Questions[1], got.Questions[2]
	if name.Title != "Your name" || !slices.Equal(name.Latest, []string{"José", "=1+1"}) {
		t.Errorf("name = %+v", name)
	}
	want := []models.ChoiceCount{{Answer: "web", Label: "The web", Responses: 2}, {Answer: "ai", Label: "AI", Responses: 1}}
	if !slices.Equal(likes.Choices, want) || likes.Others != 1 || !slices.Equal(likes.Latest, []string{"Games"}) || likes.Answered != 2 {
		t.Errorf("likes = %+v", likes)
	}
	if stars.Numbers == nil || *stars.Numbers != (models.NumberResults{Min: 2, Max: 5, Average: 3.5}) || len(stars.Choices) != 5 || stars.Choices[4].Responses != 1 {
		t.Errorf("stars = %+v", stars)
	}

}

func TestResultsOfSome(t *testing.T) {
	w, form := answered(t)
	likes := w.Answerable(form).Pages[0].Questions[1]
	var got models.FormResults
	w.Call("GET", form+"/results?question_id="+likes.ID.String()+"&answer=ai", nil).Into(http.StatusOK, &got)
	if got.Responses != 1 {
		t.Errorf("%d who like AI, want 1", got.Responses)
	}
	empty := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Empty"}).ID()
	w.Call("GET", empty+"/results", nil).Into(http.StatusOK, &got)
	w.Anyone("GET", form+"/results", nil).Is(http.StatusUnauthorized)
}

func TestDownloadingResponses(t *testing.T) {
	w, form := answered(t)
	file := w.Call("GET", form+"/responses.csv", nil)
	file.Is(http.StatusOK)
	if !strings.HasPrefix(file.Header.Get("Content-Type"), "text/csv") {
		t.Errorf("type = %s", file.Header.Get("Content-Type"))
	}
	rows, err := csv.NewReader(strings.NewReader(string(file.Body))).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows = %v, %v", rows, err)
	}
	for i, want := range [][]string{
		{"Your name", "likes", "stars", "delta", "old"},
		{"José", "The web, Games", "2", "", ""},
		{"'=1+1", "AI, Web", "5", "-5", "gone"}, // as its version called them, and no formula
	} {
		if got := rows[i][len(rows[i])-5:]; !slices.Equal(got, want) {
			t.Errorf("row %d = %q, want %q", i, got, want)
		}
	}
	entry := api.Entry(t, w.AuditLog(w.Owner, form+"/audit-log"), models.AuditResponsesExported)
	if entry.After == nil || !strings.Contains(string(*entry.After), "2") {
		t.Errorf("entry = %+v, want how many", entry)
	}
	w.CallAs(w.Unverified, "GET", form+"/responses.csv", nil).Is(http.StatusNotFound)
}
