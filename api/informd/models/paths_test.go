package models_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"uuid"

	"Informd/models"

	"github.com/TrieOH/ts/kit/fielderr"
)

func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

func to(page models.FormPage) models.Destination { return models.Destination{PageID: &page.ID} }

func when(q models.Question, op models.ConditionOp, values ...any) models.Condition {
	c := models.Condition{QuestionID: q.ID, Op: op}
	for _, v := range values {
		c.Values = append(c.Values, raw(v))
	}
	return c
}

// student is the example everyone asks for: page 1 leads to 2 or 3, and both
// go on to 4.
func student() (*models.Definition, models.Question) {
	q := models.Question{ID: uuid.NewV7(), Key: "student", Type: models.QuestionBoolean}
	d := &models.Definition{Pages: make([]models.FormPage, 4)}
	for i := range d.Pages {
		d.Pages[i].ID, d.Pages[i].Title = uuid.NewV7(), string(rune('1'+i))
	}
	d.Pages[0].Questions = []models.Question{q}
	d.Pages[0].Paths = []models.Path{{When: when(q, models.OpIs, false), GoTo: to(d.Pages[2])}}
	d.Pages[1].Next = new(to(d.Pages[3]))
	return d, q
}

func titles(pages []*models.FormPage) (out string) {
	var outSb41 strings.Builder
	for _, p := range pages {
		outSb41.WriteString(p.Title)
	}
	out += outSb41.String()
	return out
}

func TestFollow(t *testing.T) {
	d, q := student()
	if problems := d.PublishProblems(); len(problems) > 0 {
		t.Fatalf("problems = %+v", problems)
	}
	for _, c := range []struct {
		answers models.Answers
		want    string
	}{
		{models.Answers{q.ID: raw(true)}, "124"},
		{models.Answers{q.ID: raw(false)}, "134"},
		{nil, "124"},
	} {
		if got := titles(d.Follow(c.answers).Pages); got != c.want {
			t.Errorf("route of %s = %s, want %s", c.answers[q.ID], got, c.want)
		}
	}

	// An answer on a page that was left behind doesn't lead anywhere.
	late := models.Question{ID: uuid.NewV7(), Type: models.QuestionInteger}
	d.Pages[1].Questions = []models.Question{late}
	d.Pages[2].Paths = []models.Path{{When: when(late, models.OpAtLeast, 5), GoTo: models.Destination{End: true}}}
	if got := titles(d.Follow(models.Answers{q.ID: raw(false), late.ID: raw(9)}).Pages); got != "134" {
		t.Errorf("route = %s, want 134: page 2 was skipped", got)
	}
}

func TestConditions(t *testing.T) {
	q := models.Question{ID: uuid.NewV7()}
	for _, c := range []struct {
		answer any
		op     models.ConditionOp
		values []any
		want   bool
	}{
		{"a", models.OpIs, []any{"b", "a"}, true},
		{"a", models.OpIs, []any{"b"}, false},
		{[]string{"a", "c"}, models.OpIs, []any{"c"}, true},
		{[]string{"a", "c"}, models.OpIsNot, []any{"c"}, false},
		{nil, models.OpIs, []any{"a"}, false},
		{nil, models.OpIsNot, []any{"a"}, true},
		{3, models.OpAtLeast, []any{3}, true},
		{3, models.OpAtMost, []any{2.5}, false},
		{nil, models.OpAtMost, []any{2}, false},
		{"a", models.OpAnswered, nil, true},
		{nil, models.OpNotAnswered, nil, true},
	} {
		answers := models.Answers{}
		if c.answer != nil {
			answers[q.ID] = raw(c.answer)
		}
		condition := when(q, c.op, c.values...)
		if got := condition.Holds(answers); got != c.want {
			t.Errorf("%v %s %v = %t", c.answer, c.op, c.values, got)
		}
	}
}

func TestPathProblems(t *testing.T) {
	for name, c := range map[string]struct {
		change func(d *models.Definition, q models.Question)
		field  string
	}{
		"back":      {func(d *models.Definition, _ models.Question) { d.Pages[2].Next = new(to(d.Pages[0])) }, "pages[2].next"},
		"to itself": {func(d *models.Definition, _ models.Question) { d.Pages[2].Next = new(to(d.Pages[2])) }, "pages[2].next"},
		"nowhere": {func(d *models.Definition, _ models.Question) {
			d.Pages[2].Next = &models.Destination{PageID: new(uuid.NewV7())}
		}, "pages[2].next"},
		"both":         {func(d *models.Definition, _ models.Question) { d.Pages[1].Next.End = true }, "pages[1].next"},
		"unreachable":  {func(d *models.Definition, _ models.Question) { d.Pages[0].Paths = nil }, "pages[2]"},
		"wrong value":  {func(d *models.Definition, q models.Question) { d.Pages[0].Paths[0].When = when(q, models.OpIs, "no") }, "pages[0].paths[0].when"},
		"not a number": {func(d *models.Definition, q models.Question) { d.Pages[0].Paths[0].When = when(q, models.OpAtLeast, 1) }, "pages[0].paths[0].when"},
		"shown by itself": {func(d *models.Definition, q models.Question) {
			d.Pages[0].Questions[0].ShowIf = &models.ShowIf{Match: models.MatchAll, Conditions: []models.Condition{when(q, models.OpAnswered)}}
		}, "pages[0].questions[0].show_if.conditions[0].question_id"},
		"about the later": {func(d *models.Definition, _ models.Question) { d.Pages[0].Paths[0].When.QuestionID = uuid.NewV7() }, "pages[0].paths[0].when.question_id"},
	} {
		d, q := student()
		c.change(d, q)
		problems := d.PublishProblems()
		if !slices.ContainsFunc(problems, func(p fielderr.Field) bool { return p.Field == c.field }) {
			t.Errorf("%s: problems = %+v, want one at %s", name, problems, c.field)
		}
	}
}

func TestShowing(t *testing.T) {
	d, student := student()
	course := models.Question{ID: uuid.NewV7(), Type: models.QuestionText, ShowIf: &models.ShowIf{
		Match: models.MatchAll, Conditions: []models.Condition{when(student, models.OpIs, true)},
	}}
	either := models.Question{ID: uuid.NewV7(), Type: models.QuestionText, ShowIf: &models.ShowIf{
		Match: models.MatchAny, Conditions: []models.Condition{when(course, models.OpAnswered), when(student, models.OpIs, false)},
	}}
	d.Pages[0].Questions = append(d.Pages[0].Questions, course, either)
	if problems := d.PublishProblems(); len(problems) > 0 {
		t.Fatalf("problems = %+v", problems)
	}
	for name, c := range map[string]struct {
		answers models.Answers
		asked   []uuid.UUID
		counted int
	}{
		"nothing yet":        {nil, []uuid.UUID{student.ID}, 0},
		"a student":          {models.Answers{student.ID: raw(true)}, []uuid.UUID{student.ID, course.ID}, 1},
		"with a course":      {models.Answers{student.ID: raw(true), course.ID: raw("CS")}, []uuid.UUID{student.ID, course.ID, either.ID}, 2},
		"changed their mind": {models.Answers{student.ID: raw(false), course.ID: raw("CS")}, []uuid.UUID{student.ID, either.ID}, 1},
	} {
		way := d.Follow(c.answers)
		if len(way.Asked) != len(c.asked) || len(way.Answers) != c.counted {
			t.Errorf("%s: asked %d questions and counted %d answers, want %d and %d", name, len(way.Asked), len(way.Answers), len(c.asked), c.counted)
		}
		for _, id := range c.asked {
			if way.Asked[id] == nil {
				t.Errorf("%s: a question that should show doesn't", name)
			}
		}
	}
}

func TestDefaults(t *testing.T) {
	d, q := student()
	d.Pages[0].Questions[0].Default = new(raw("yes"))
	if problems := d.PublishProblems(); len(problems) != 1 || problems[0].Field != "pages[0].questions[0].default" {
		t.Errorf("problems = %+v, want the default of %s", problems, q.Key)
	}
}
