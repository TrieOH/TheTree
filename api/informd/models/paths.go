package models

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"uuid"

	"github.com/TrieOH/ts/kit/fielderr"
)

// @ Where to go after a page: another page further on, or the end. Exactly
// @ one of them.
type Destination struct {
	PageID *uuid.UUID `json:"page_id,omitempty"`
	// @ True to finish the form.
	End bool `json:"end,omitempty"`
}

// @ A way out of a page that depends on an answer.
type Path struct {
	When Condition   `json:"when"  validate:"structonly"`
	GoTo Destination `json:"go_to"`
}

// @ When a question shows. It's about earlier questions, on the same page or
// @ before. A question that isn't shown isn't asked, so it's never required.
type ShowIf struct {
	// @ If all the conditions have to be true, or any of them.
	Match      Match       `json:"match"      validate:"required,oneof=all any" example:"all"`
	Conditions []Condition `json:"conditions" validate:"min=1,max=20"`
}

type Match string

const (
	MatchAll Match = "all"
	MatchAny Match = "any"
)

func (s *ShowIf) holds(answers Answers) bool {
	if s == nil {
		return true
	}
	for i := range s.Conditions {
		if s.Conditions[i].Holds(answers) == (s.Match == MatchAny) {
			return s.Match == MatchAny
		}
	}
	return s.Match == MatchAll
}

type ConditionOp string

const (
	OpIs          ConditionOp = "is"
	OpIsNot       ConditionOp = "is_not"
	OpAtLeast     ConditionOp = "at_least"
	OpAtMost      ConditionOp = "at_most"
	OpAnswered    ConditionOp = "answered"
	OpNotAnswered ConditionOp = "not_answered"
)

// @ Something about an earlier answer that is true or not.
type Condition struct {
	QuestionID uuid.UUID `json:"question_id" validate:"required"`
	// @ `is` and `is_not` compare with any of `values`. In a select with
	// @ several answers, `is` is true when one of them was chosen. `at_least`
	// @ and `at_most` are for numbers.
	Op ConditionOp `json:"op" validate:"required,oneof=is is_not at_least at_most answered not_answered" example:"is"`
	// @ Written like answers: an option's ID, a number, true or false.
	// @ `answered` and `not_answered` have none.
	Values []json.RawMessage `json:"values,omitempty" validate:"max=100"`
}

// Holds says if the condition is true. A question nobody answered is neither
// something nor at least something, but it is not something.
func (c *Condition) Holds(answers Answers) bool {
	raw, answered := answers[c.QuestionID]
	switch c.Op {
	case OpAnswered:
		return answered
	case OpNotAnswered:
		return !answered
	case OpIs:
		return answered && c.matches(raw)
	case OpIsNot:
		return !answered || !c.matches(raw)
	case OpAtLeast, OpAtMost:
		var got, limit float64
		if !answered || json.Unmarshal(raw, &got) != nil || json.Unmarshal(c.Values[0], &limit) != nil {
			return false
		}
		if c.Op == OpAtLeast {
			return got >= limit
		}
		return got <= limit
	default:
		return false
	}
}

func (c *Condition) matches(raw json.RawMessage) bool {
	got := decoded(raw)
	chosen, several := got.([]any)
	if !several {
		chosen = []any{got}
	}
	return slices.ContainsFunc(c.Values, func(value json.RawMessage) bool {
		want := decoded(value)
		return slices.ContainsFunc(chosen, func(one any) bool { return reflect.DeepEqual(one, want) })
	})
}

func decoded(raw json.RawMessage) any {
	var v any
	_ = json.Unmarshal(raw, &v) // it came as JSON
	return v
}

// problem is what is wrong with a condition on a question, "" when nothing.
func (c *Condition) problem(on *Question) string {
	count := len(c.Values)
	switch c.Op {
	case OpAnswered, OpNotAnswered:
		if count > 0 {
			return "this kind of condition has no values"
		}
	case OpAtLeast, OpAtMost:
		if !slices.Contains(numbers, on.Type) {
			return "only a number can be at least or at most something"
		}
		if _, ok := decodedOne(c.Values).(float64); !ok {
			return "this kind of condition needs one number"
		}
	case OpIs, OpIsNot:
		if count == 0 {
			return "say which answers it is about"
		}
		for _, value := range c.Values {
			if !on.couldBe(decoded(value)) {
				return fmt.Sprintf("%s can't be an answer to that question", value)
			}
		}
	}
	return ""
}

// numbers are the types that are answered with one.
var numbers = []QuestionType{QuestionInteger, QuestionNumber, QuestionRating, QuestionScale}

func decodedOne(values []json.RawMessage) any {
	if len(values) != 1 {
		return nil
	}
	return decoded(values[0])
}

// couldBe says if a single value has the shape of an answer to the question.
func (q *Question) couldBe(value any) bool {
	switch q.Type {
	case QuestionInteger, QuestionNumber, QuestionRating, QuestionScale:
		_, ok := value.(float64)
		return ok
	case QuestionBoolean:
		_, ok := value.(bool)
		return ok
	case QuestionSelect:
		id, ok := value.(string)
		return ok && slices.ContainsFunc(q.Select.Options, func(o Option) bool { return o.ID == id })
	case QuestionFile:
		return false
	default:
		_, ok := value.(string)
		return ok
	}
}

// next is the index of the page after one, or len(d.Pages) for the end.
// Publishing checked that every destination exists.
func (d *Definition) next(index int, answers Answers) int {
	page := &d.Pages[index]
	for i := range page.Paths {
		if page.Paths[i].When.Holds(answers) {
			return d.indexOf(page.Paths[i].GoTo)
		}
	}
	if page.Next != nil {
		return d.indexOf(*page.Next)
	}
	return index + 1
}

// indexOf is -1 for a page that isn't there.
func (d *Definition) indexOf(to Destination) int {
	if to.PageID == nil {
		return len(d.Pages)
	}
	return slices.IndexFunc(d.Pages, func(p FormPage) bool { return p.ID == *to.PageID })
}

// Way is what someone goes through with their answers.
type Way struct {
	Pages []*FormPage
	// Asked are the questions they see, by ID.
	Asked map[uuid.UUID]*Question
	// Answers are the ones to those questions. Any other doesn't count, not
	// even for the way on: they went back and chose something else.
	Answers Answers
}

// Follow walks through the form with some answers.
func (d *Definition) Follow(answers Answers) Way {
	way := Way{Asked: map[uuid.UUID]*Question{}, Answers: Answers{}}
	for i := 0; i < len(d.Pages); {
		page := &d.Pages[i]
		way.Pages = append(way.Pages, page)
		for j := range page.Questions {
			q := &page.Questions[j]
			if !q.ShowIf.holds(way.Answers) {
				continue
			}
			way.Asked[q.ID] = q
			if answer, ok := answers[q.ID]; ok {
				way.Answers[q.ID] = answer
			}
		}
		next := d.next(i, way.Answers)
		if next <= i {
			break // only in a draft: publishing refuses it
		}
		i = next
	}
	return way
}

// PublishProblems are the ones that keep a draft from being published: ways that
// lead nowhere or back, pages nobody can reach, and questions that depend on
// something that comes later or start with an answer they wouldn't take.
func (d *Definition) PublishProblems() []fielderr.Field {
	var out []fielderr.Field
	bad := func(field, message string) { out = append(out, fielderr.Field{Field: field, Message: message}) }
	reached := map[int]bool{0: true}
	seen := map[uuid.UUID]*Question{} // the questions so far
	about := func(field string, c *Condition, missing string) {
		if on := seen[c.QuestionID]; on == nil {
			bad(field+".question_id", missing)
		} else if problem := c.problem(on); problem != "" {
			bad(field, problem)
		}
	}
	for i := range d.Pages {
		page := &d.Pages[i]
		at := fmt.Sprintf("pages[%d]", i)
		for j := range page.Questions {
			q := &page.Questions[j]
			if q.ShowIf != nil {
				for k := range q.ShowIf.Conditions {
					about(fmt.Sprintf("%s.questions[%d].show_if.conditions[%d]", at, j, k), &q.ShowIf.Conditions[k], "it has to be an earlier question")
				}
			}
			if q.Default != nil {
				_, err := q.check(*q.Default)
				if err != nil {
					bad(fmt.Sprintf("%s.questions[%d].default", at, j), err.Error())
				}
			}
			seen[q.ID] = q
		}
		leads := func(field string, to Destination) {
			index := d.indexOf(to)
			switch {
			case to.End == (to.PageID != nil):
				bad(field, "send page_id, or end as true")
			case index < 0:
				bad(field, "no page has this id")
			case index <= i:
				bad(field, "a path only goes forward")
			case reached[i]:
				reached[index] = true
			}
		}
		for j := range page.Paths {
			path := &page.Paths[j]
			field := fmt.Sprintf("%s.paths[%d]", at, j)
			leads(field+".go_to", path.GoTo)
			about(field+".when", &path.When, "it has to be a question on this page or an earlier one")
		}
		if page.Next != nil {
			leads(at+".next", *page.Next)
		} else if reached[i] {
			reached[i+1] = true
		}
		if !reached[i] {
			bad(at, "nobody can reach this page")
		}
	}
	return out
}
