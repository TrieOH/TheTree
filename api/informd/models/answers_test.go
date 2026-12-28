package models_test

import (
	"math/rand/v2"
	"strings"
	"testing"
	"uuid"

	"Informd/models"
)

func TestCheckingEachType(t *testing.T) {
	options := &models.Select{Options: []models.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}, {ID: "c", Label: "C"}}}
	several := &models.Select{Multiple: true, Options: options.Options}
	open := &models.Select{Multiple: true, AllowOther: true, Options: options.Options}
	stars := &models.Scale{Min: 1, Max: 5}
	limits := func(low, high float64) *models.Limits { return &models.Limits{Min: &low, Max: &high} }
	for _, c := range []struct {
		q    models.Question
		good map[any]string // what is sent, and how it's kept
		bad  []any
	}{
		{models.Question{Type: models.QuestionText}, map[any]string{"  Ana\r\n ": `"Ana"`}, []any{1, true, strings.Repeat("a", 10_001)}},
		{models.Question{Type: models.QuestionText, Limits: limits(2, 3)}, map[any]string{"ção": `"ção"`}, []any{"a", "abcd"}},
		{models.Question{Type: models.QuestionEmail}, map[any]string{"Ana@X.com ": `"ana@x.com"`}, []any{"ana", "ana@"}},
		{models.Question{Type: models.QuestionPhone}, map[any]string{"+55 (22) 99999-8888": `"+55 (22) 99999-8888"`}, []any{"call me", "12"}},
		{models.Question{Type: models.QuestionURL}, map[any]string{"https://x.com/a": `"https://x.com/a"`}, []any{"x.com", "javascript:alert(1)"}},
		{models.Question{Type: models.QuestionInteger, Limits: limits(0, 10)}, map[any]string{0: "0", 10: "10"}, []any{-1, 11, 1.5, "3"}},
		{models.Question{Type: models.QuestionNumber}, map[any]string{1.5: "1.5"}, []any{"1.5"}},
		{models.Question{Type: models.QuestionBoolean}, map[any]string{false: "false"}, []any{"false", 0}},
		{models.Question{Type: models.QuestionDate}, map[any]string{"2028-02-29": `"2028-02-29"`}, []any{"2026-02-29", "29/02/2028"}},
		{models.Question{Type: models.QuestionTime}, map[any]string{"23:59": `"23:59"`}, []any{"24:00", "9pm"}},
		{models.Question{Type: models.QuestionDatetime}, map[any]string{"2026-12-28T14:30:00-03:00": `"2026-12-28T14:30:00-03:00"`}, []any{"2026-12-28 14:30"}},
		{models.Question{Type: models.QuestionSelect, Select: options}, map[any]string{"a": `"a"`}, []any{"d", []string{"a"}}},
		{models.Question{Type: models.QuestionSelect, Select: several, Limits: limits(1, 2)}, nil, []any{"a", []string{"a", "a"}, []string{"a", "d"}, []string{"a", "b", "c"}}},
		{models.Question{Type: models.QuestionLongText}, map[any]string{"a\n\nb": `"a\n\nb"`}, []any{7}},
		{models.Question{Type: models.QuestionCPF}, map[any]string{"529.982.247-25": `"52998224725"`}, []any{"529.982.247-24", "111.111.111-11", "11.222.333/0001-81"}},
		{models.Question{Type: models.QuestionRating, Scale: stars}, map[any]string{5: "5"}, []any{0, 6, 4.5, "5"}},
		{models.Question{Type: models.QuestionScale, Scale: &models.Scale{Min: 0, Max: 10}}, map[any]string{0: "0"}, []any{11}},
		{models.Question{Type: models.QuestionSelect, Select: options}, nil, []any{map[string]string{"other": "mine"}}},
		{models.Question{Type: models.QuestionSelect, Select: open}, nil, []any{[]any{map[string]string{"other": " "}}, []any{"a", map[string]string{"mine": "x"}}}},
	} {
		c.q.ID = uuid.NewV7()
		d := &models.Definition{Pages: []models.FormPage{{ID: uuid.NewV7(), Questions: []models.Question{c.q}}}}
		for sent, want := range c.good {
			way, problems := d.CheckAnswers(models.Answers{c.q.ID: raw(sent)})
			if len(problems) > 0 || string(way.Answers[c.q.ID]) != want {
				t.Errorf("%s: %v is kept as %s, want %s (%+v)", c.q.Type, sent, way.Answers[c.q.ID], want, problems)
			}
		}
		for _, sent := range c.bad {
			_, problems := d.CheckAnswers(models.Answers{c.q.ID: raw(sent)})
			if len(problems) != 1 || problems[0].Field != "answers."+c.q.ID.String() {
				t.Errorf("%s takes %v: %+v", c.q.Type, sent, problems)
			}
		}
	}
}

func TestOnlyTheWayCounts(t *testing.T) {
	d, student := student()
	name := models.Question{ID: uuid.NewV7(), Type: models.QuestionText, Required: true}
	job := models.Question{ID: uuid.NewV7(), Type: models.QuestionText, Required: true}
	d.Pages[1].Questions, d.Pages[2].Questions = []models.Question{name}, []models.Question{job}
	answers := models.Answers{student.ID: raw(true), name.ID: raw(" "), job.ID: raw(7)}
	_, problems := d.CheckAnswers(answers)
	if len(problems) != 1 || problems[0].Field != "answers."+name.ID.String() {
		t.Errorf("problems = %+v, want only the empty name: page 3 isn't on the way", problems)
	}
	answers[name.ID] = raw("Ana")
	way, problems := d.CheckAnswers(answers)
	if len(problems) > 0 || len(way.Answers) != 2 {
		t.Errorf("answers = %v (%+v), want the job left out", way.Answers, problems)
	}
	_, problems = d.CheckAnswers(models.Answers{uuid.NewV7(): raw("x"), name.ID: raw("Ana")})
	if len(problems) != 1 {
		t.Errorf("a question from nowhere: %+v", problems)
	}
}

// Whatever people send, what is kept passes again and stays the same, and the
// way only goes forward.
func TestCheckingAgainChangesNothing(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same forms every time
	values := []any{nil, "", " a ", "b", true, false, 0, 3, 7.5, []string{"a"}, []string{"a", "b"}, []any{}, map[string]int{"a": 1}}
	kinds := []models.QuestionType{models.QuestionText, models.QuestionInteger, models.QuestionBoolean, models.QuestionSelect}
	for range 2000 {
		d := &models.Definition{Pages: make([]models.FormPage, 1+random.IntN(5))}
		for i := range d.Pages {
			d.Pages[i].ID = uuid.NewV7()
		}
		questions := make([]models.Question, 0, 20)
		answers := models.Answers{}
		condition := func() models.Condition {
			ops := []models.ConditionOp{models.OpIs, models.OpIsNot, models.OpAnswered, models.OpNotAnswered, models.OpAtLeast}
			return when(questions[random.IntN(len(questions))], ops[random.IntN(len(ops))], values[1+random.IntN(8)])
		}
		for i := range d.Pages {
			for range random.IntN(4) {
				q := models.Question{ID: uuid.NewV7(), Type: kinds[random.IntN(len(kinds))], Required: random.IntN(3) == 0}
				if q.Type == models.QuestionSelect {
					q.Select = &models.Select{Multiple: random.IntN(2) == 0, Options: []models.Option{{ID: "a"}, {ID: "b"}}}
				}
				if len(questions) > 0 && random.IntN(3) == 0 {
					q.ShowIf = &models.ShowIf{Match: models.MatchAny, Conditions: []models.Condition{condition()}}
				}
				questions = append(questions, q)
				d.Pages[i].Questions = append(d.Pages[i].Questions, q)
				if random.IntN(4) > 0 {
					answers[q.ID] = raw(values[random.IntN(len(values))])
				}
			}
			if len(questions) > 0 && random.IntN(2) == 0 {
				d.Pages[i].Paths = []models.Path{{When: condition(), GoTo: to(d.Pages[random.IntN(len(d.Pages))])}}
			}
		}
		way, problems := d.CheckAnswers(answers)
		if len(way.Pages) > len(d.Pages) {
			t.Fatalf("went through %d pages of %d", len(way.Pages), len(d.Pages))
		}
		for id := range way.Answers {
			if way.Asked[id] == nil {
				t.Fatal("an answer counts to a question nobody saw")
			}
		}
		if len(problems) > 0 {
			continue
		}
		again, problems := d.CheckAnswers(way.Answers)
		if len(problems) > 0 || !again.Answers.Same(way.Answers) || titles(again.Pages) != titles(way.Pages) {
			t.Fatalf("checking what was kept: %+v, %v and then %v", problems, way.Answers, again.Answers)
		}
	}
}

func TestAnOptionOfTheirOwn(t *testing.T) {
	q := models.Question{ID: uuid.NewV7(), Type: models.QuestionSelect, Select: &models.Select{
		Multiple: true, AllowOther: true, Options: []models.Option{{ID: "a", Label: "A"}},
	}}
	d := &models.Definition{Pages: []models.FormPage{{ID: uuid.NewV7(), Questions: []models.Question{q}}}}
	way, problems := d.CheckAnswers(models.Answers{q.ID: raw([]any{"a", map[string]string{"other": " Rust "}})})
	if want := `["a",{"other":"Rust"}]`; len(problems) > 0 || string(way.Answers[q.ID]) != want {
		t.Errorf("kept as %s, want %s (%+v)", way.Answers[q.ID], want, problems)
	}
}

func TestSameKind(t *testing.T) {
	stars := func(most int) *models.Question {
		return &models.Question{Type: models.QuestionRating, Scale: &models.Scale{Min: 1, Max: most}}
	}
	text, long := &models.Question{Type: models.QuestionText}, &models.Question{Type: models.QuestionLongText}
	if !text.SameKind(long) || !stars(5).SameKind(stars(5)) {
		t.Error("answers that fit together are refused")
	}
	if stars(5).SameKind(stars(10)) || text.SameKind(stars(5)) {
		t.Error("answers that don't fit together are put together")
	}
}
