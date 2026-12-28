package models

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/types"
)

// @ Something that comes with the link and nobody is asked, like where it was
// @ shared. Whoever answers can change it, so it proves nothing.
type HiddenField struct {
	// @ How the link and the response call it. No question has the same key.
	Key string `json:"key" validate:"required,max=64" example:"source"`
}

// maxHidden is the longest value of a hidden field.
const maxHidden = 500

// HiddenValues are the values the form asked for. Anything else is left out:
// links pick up all sorts of things.
func (d *Definition) HiddenValues(sent map[string]string) map[string]string {
	out := map[string]string{}
	for _, field := range d.Hidden {
		value := types.Clean(sent[field.Key])
		if value != "" && utf8.RuneCountInString(value) <= maxHidden {
			out[field.Key] = value
		}
	}
	return out
}

// CheckGiven checks some answers on their own: nothing is missing, and where
// they are in the form doesn't matter.
func (d *Definition) CheckGiven(answers Answers) (Answers, []fielderr.Field) {
	var problems []fielderr.Field
	questions, out := d.Questions(), Answers{}
	for id, raw := range answers {
		q := questions[id]
		if q == nil || q.Type == QuestionNote || q.Type == QuestionFile {
			problems = append(problems, fielderr.Field{Field: "answers." + id.String(), Message: "no question that can be filled in has this id"})
			continue
		}
		value, err := q.check(raw)
		if err != nil {
			problems = append(problems, fielderr.Field{Field: "answers." + id.String(), Message: err.Error()})
			continue
		}
		out[id] = value
	}
	slices.SortFunc(problems, func(a, b fielderr.Field) int { return strings.Compare(a.Field, b.Field) })
	return out, problems
}

// @ The body of prefillForm.
type PrefillInput struct {
	// @ By the question's ID, as they would be answered.
	Answers Answers `json:"answers"`
	// @ By the hidden field's key.
	Hidden map[string]string `json:"hidden"`
}

// @ A link to the form's page. Each answer goes under its question's key, as
// @ JSON, and each hidden field under its own.
type PrefilledLink struct {
	URL string `json:"url"`
}
