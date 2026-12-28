package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"uuid"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/validator"
)

// @ What a form asks: its pages, in order.
type Definition struct {
	Pages []FormPage `json:"pages" validate:"max=100"`
}

// @ A page of a form.
type FormPage struct {
	// @ Leave it out for a new page.
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"                 validate:"required,max=255"   example:"About you"`
	Description *string   `json:"description,omitempty" validate:"omitempty,max=5000"`
	// @ In order.
	Questions []Question `json:"questions" validate:"max=200"`
	// @ Ways out that depend on an answer. The first one that is true counts.
	Paths []Path `json:"paths,omitempty" validate:"max=50"`
	// @ Where to go when no path is true. Left out, it's the page after this
	// @ one, or the end.
	Next *Destination `json:"next,omitempty"`
}

type QuestionType string

const (
	QuestionText     QuestionType = "text"
	QuestionEmail    QuestionType = "email"
	QuestionPhone    QuestionType = "phone"
	QuestionURL      QuestionType = "url"
	QuestionInteger  QuestionType = "integer"
	QuestionNumber   QuestionType = "number"
	QuestionBoolean  QuestionType = "boolean"
	QuestionDate     QuestionType = "date"
	QuestionTime     QuestionType = "time"
	QuestionDatetime QuestionType = "datetime"
	QuestionSelect   QuestionType = "select"
	QuestionFile     QuestionType = "file"
)

// @ A question. Its ID and its options' IDs stay the same between versions,
// @ which is what keeps its answers together.
type Question struct {
	// @ Leave it out for a new question.
	ID uuid.UUID `json:"id"`
	// @ A name for apps to know the question by, unique in the form: small
	// @ letters, digits and underscores.
	Key         string       `json:"key"                   validate:"required,max=64"                                                                           example:"full_name"`
	Title       string       `json:"title"                 validate:"required,max=1000"                                                                         example:"What is your name?"`
	Description *string      `json:"description,omitempty" validate:"omitempty,max=5000"`
	Type        QuestionType `json:"type"                  validate:"required,oneof=text email phone url integer number boolean date time datetime select file" example:"text"`
	Required    bool         `json:"required"`
	Placeholder *string      `json:"placeholder,omitempty" validate:"omitempty,max=255"`
	Limits      *Limits      `json:"limits,omitempty"`
	// @ The answer that is there to begin with.
	Default *json.RawMessage `json:"default,omitempty"`
	// @ Needed when `type` is `select`, and only then.
	Select *Select `json:"select,omitempty" validate:"omitempty,structonly"`
	// @ When to ask it. Left out, always.
	ShowIf *ShowIf `json:"show_if,omitempty" validate:"omitempty,structonly"`
}

// @ How long a text can be, how large a number, or how many options can be
// @ chosen when a select takes several.
type Limits struct {
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
}

// @ How a select question looks and what it offers.
type Select struct {
	// @ If more than one option can be chosen.
	Multiple bool          `json:"multiple"`
	Display  SelectDisplay `json:"display"  validate:"required,oneof=list dropdown" example:"list"`
	Options  []Option      `json:"options"  validate:"min=1,max=500"`
}

type SelectDisplay string

const (
	DisplayList     SelectDisplay = "list"
	DisplayDropdown SelectDisplay = "dropdown"
)

// @ One option of a select question.
type Option struct {
	// @ What an answer holds. Choose your own, or leave it out for a new one.
	ID    string `json:"id"    validate:"max=64"           example:"ai"`
	Label string `json:"label" validate:"required,max=500" example:"Artificial intelligence"`
}

// Fill gives an ID to everything new, and trims the texts.
func (d *Definition) Fill() {
	if d.Pages == nil {
		d.Pages = []FormPage{}
	}
	for i := range d.Pages {
		page := &d.Pages[i]
		if page.ID == uuid.Nil() {
			page.ID = uuid.NewV7()
		}
		page.Title = strings.TrimSpace(page.Title)
		if page.Questions == nil {
			page.Questions = []Question{}
		}
		for j := range page.Questions {
			page.Questions[j].fill()
		}
	}
}

func (q *Question) fill() {
	if q.ID == uuid.Nil() {
		q.ID = uuid.NewV7()
	}
	q.Title = strings.TrimSpace(q.Title)
	if q.Select == nil {
		return
	}
	for i := range q.Select.Options {
		if q.Select.Options[i].ID == "" {
			q.Select.Options[i].ID = uuid.New().String()
		}
	}
}

var keyFormat = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Problems are what is wrong with it. The names of the fields lead to the
// exact one, like pages[0].questions[2].key: that is why each part is checked
// here, and none of the tags dives into the next.
func (d *Definition) Problems() []fielderr.Field {
	var out []fielderr.Field
	bad := func(field, format string, args ...any) {
		out = append(out, fielderr.Field{Field: field, Message: fmt.Sprintf(format, args...)})
	}
	check := func(at string, part any) {
		failed, _ := errors.AsType[*validator.Error](validator.Validate(part))
		for _, f := range failed.FieldList() {
			bad(at+"."+f.Field, "%s", f.Message)
		}
	}
	ids, keys := map[uuid.UUID]bool{}, map[string]bool{}
	for i := range d.Pages {
		page := &d.Pages[i]
		at := fmt.Sprintf("pages[%d]", i)
		check(at, page)
		if ids[page.ID] {
			bad(at+".id", "another page or question has this id")
		}
		ids[page.ID] = true
		for j := range page.Paths {
			check(fmt.Sprintf("%s.paths[%d].when", at, j), &page.Paths[j].When)
		}
		for j := range page.Questions {
			q := &page.Questions[j]
			at := fmt.Sprintf("%s.questions[%d]", at, j)
			check(at, q)
			if q.ShowIf != nil {
				check(at+".show_if", q.ShowIf)
				for k := range q.ShowIf.Conditions {
					check(fmt.Sprintf("%s.show_if.conditions[%d]", at, k), &q.ShowIf.Conditions[k])
				}
			}
			if ids[q.ID] {
				bad(at+".id", "another page or question has this id")
			}
			ids[q.ID] = true
			if q.Key != "" && !keyFormat.MatchString(q.Key) {
				bad(at+".key", "use small letters, digits and underscores, and don't start with a digit")
			}
			if keys[q.Key] {
				bad(at+".key", "another question has the key %s", q.Key)
			}
			keys[q.Key] = true
			if (q.Type == QuestionSelect) != (q.Select != nil) {
				bad(at+".select", "a select question needs it, and no other has it")
			}
			if problem := q.limitProblem(); problem != "" {
				bad(at+".limits", "%s", problem)
			}
			if q.Select == nil {
				continue
			}
			check(at+".select", q.Select)
			options := map[string]bool{}
			for k := range q.Select.Options {
				option := &q.Select.Options[k]
				check(fmt.Sprintf("%s.select.options[%d]", at, k), option)
				if options[option.ID] {
					bad(fmt.Sprintf("%s.select.options[%d].id", at, k), "another option has the id %s", option.ID)
				}
				options[option.ID] = true
			}
		}
	}
	return out
}

// Questions are all of them, by ID.
func (d *Definition) Questions() map[uuid.UUID]*Question {
	out := map[uuid.UUID]*Question{}
	for i := range d.Pages {
		for j := range d.Pages[i].Questions {
			q := &d.Pages[i].Questions[j]
			out[q.ID] = q
		}
	}
	return out
}

// SameKind says if answers to both can be put together.
func (q *Question) SameKind(other *Question) bool {
	return q.Type == other.Type && (q.Select == nil || q.Select.Multiple == other.Select.Multiple)
}
