package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"uuid"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/validator"
)

// @ What a form asks: its pages, in order.
type Definition struct {
	Pages  []FormPage    `json:"pages"            validate:"max=100"`
	Hidden []HiddenField `json:"hidden,omitempty" validate:"max=20"`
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
	QuestionLongText QuestionType = "long_text"
	QuestionEmail    QuestionType = "email"
	QuestionCPF      QuestionType = "cpf"
	QuestionPhone    QuestionType = "phone"
	QuestionURL      QuestionType = "url"
	QuestionInteger  QuestionType = "integer"
	QuestionNumber   QuestionType = "number"
	QuestionBoolean  QuestionType = "boolean"
	QuestionDate     QuestionType = "date"
	QuestionTime     QuestionType = "time"
	QuestionDatetime QuestionType = "datetime"
	QuestionSelect   QuestionType = "select"
	QuestionRating   QuestionType = "rating"
	QuestionScale    QuestionType = "scale"
	QuestionFile     QuestionType = "file"
	// QuestionNote asks nothing: it's a text or a picture between questions.
	QuestionNote QuestionType = "note"
)

// @ A question, or with the type `note` a text or a picture between them. Its ID and its options' IDs stay the same between versions,
// @ which is what keeps its answers together.
type Question struct {
	// @ Leave it out for a new question.
	ID uuid.UUID `json:"id"`
	// @ A name for apps to know the question by, unique in the form: small
	// @ letters, digits and underscores. A note needs none.
	Key         string       `json:"key"                   validate:"max=64"                                                                                                                    example:"full_name"`
	Title       string       `json:"title"                 validate:"required,max=1000"                                                                                                         example:"What is your name?"`
	Description *string      `json:"description,omitempty" validate:"omitempty,max=5000"`
	Type        QuestionType `json:"type"                  validate:"required,oneof=text long_text email cpf phone url integer number boolean date time datetime select rating scale file note" example:"text"`
	Required    bool         `json:"required"`
	Placeholder *string      `json:"placeholder,omitempty" validate:"omitempty,max=255"`
	Limits      *Limits      `json:"limits,omitempty"`
	// @ The answer that is there to begin with.
	Default *json.RawMessage `json:"default,omitempty"`
	// @ Needed when `type` is `select`, and only then.
	Select *Select `json:"select,omitempty" validate:"omitempty,structonly"`
	// @ Needed when `type` is `rating` or `scale`, and only then.
	Scale *Scale `json:"scale,omitempty" validate:"omitempty,structonly"`
	// @ What a `file` question takes.
	Files *FileRules `json:"files,omitempty" validate:"omitempty,structonly"`
	// @ A picture to show with it.
	Image *Image `json:"image,omitempty" validate:"omitempty,structonly"`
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
	// @ If people can write an option of their own. It's answered as
	// @ `{"other": "what they wrote"}`, in the place of an option's ID.
	AllowOther bool `json:"allow_other,omitempty"`
}

// @ The numbers of a rating, which goes from 1 and is shown as stars, or of a
// @ scale, like 0 to 10.
type Scale struct {
	// @ 0 or 1, and 1 for a rating.
	Min int `json:"min" validate:"min=0,max=1"  example:"1"`
	Max int `json:"max" validate:"min=2,max=10" example:"5"`
	// @ What the lowest number means.
	MinLabel *string `json:"min_label,omitempty" validate:"omitempty,max=100" example:"Not at all"`
	// @ What the highest number means.
	MaxLabel *string `json:"max_label,omitempty" validate:"omitempty,max=100" example:"Very much"`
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
	if q.Image != nil {
		q.Image.URL = ""
	}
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

// problems collects what is wrong with a definition. The names of the fields
// lead to the exact one, like pages[0].questions[2].key: that is why each part
// is checked on its own, and none of the tags dives into the next.
type problems struct {
	list []fielderr.Field
	ids  map[uuid.UUID]bool
	keys map[string]bool
}

func (p *problems) bad(field, format string, args ...any) {
	p.list = append(p.list, fielderr.Field{Field: field, Message: fmt.Sprintf(format, args...)})
}

// tags checks the validate tags of one part.
func (p *problems) tags(at string, part any) {
	failed, _ := errors.AsType[*validator.Error](validator.Validate(part))
	for _, f := range failed.FieldList() {
		p.bad(at+"."+f.Field, "%s", f.Message)
	}
}

func (p *problems) id(at string, id uuid.UUID) {
	if p.ids[id] {
		p.bad(at+".id", "another page or question has this id")
	}
	p.ids[id] = true
}

// Problems are what is wrong with it.
func (d *Definition) Problems() []fielderr.Field {
	p := &problems{ids: map[uuid.UUID]bool{}, keys: map[string]bool{}}
	for i := range d.Pages {
		page := &d.Pages[i]
		at := fmt.Sprintf("pages[%d]", i)
		p.tags(at, page)
		p.id(at, page.ID)
		for j := range page.Paths {
			p.tags(fmt.Sprintf("%s.paths[%d].when", at, j), &page.Paths[j].When)
		}
		for j := range page.Questions {
			p.question(fmt.Sprintf("%s.questions[%d]", at, j), &page.Questions[j])
		}
	}
	for i, field := range d.Hidden {
		at := fmt.Sprintf("hidden[%d]", i)
		p.tags(at, &field)
		p.key(at, &Question{Key: field.Key})
	}
	return p.list
}

func (p *problems) question(at string, q *Question) {
	p.tags(at, q)
	p.id(at, q.ID)
	p.key(at, q)
	if q.Image != nil {
		p.tags(at+".image", q.Image)
	}
	if q.ShowIf != nil {
		p.tags(at+".show_if", q.ShowIf)
		for k := range q.ShowIf.Conditions {
			p.tags(fmt.Sprintf("%s.show_if.conditions[%d]", at, k), &q.ShowIf.Conditions[k])
		}
	}
	ranked := q.Type == QuestionRating || q.Type == QuestionScale
	if ranked != (q.Scale != nil) {
		p.bad(at+".scale", "a rating or a scale needs it, and no other question has it")
	}
	if q.Scale != nil {
		p.tags(at+".scale", q.Scale)
		if q.Type == QuestionRating && q.Scale.Min != 1 {
			p.bad(at+".scale.min", "a rating starts at 1")
		}
	}
	if q.Files != nil {
		p.tags(at+".files", q.Files)
		if q.Type != QuestionFile {
			p.bad(at+".files", "only a file question has it")
		}
		if q.Files.unknownKind() {
			p.bad(at+".files.kinds", "use image, pdf, document, spreadsheet, presentation, audio, video or archive")
		}
	}
	if problem := q.limitProblem(); problem != "" {
		p.bad(at+".limits", "%s", problem)
	}
	if (q.Type == QuestionSelect) != (q.Select != nil) {
		p.bad(at+".select", "a select question needs it, and no other has it")
	}
	if q.Select != nil {
		p.options(at+".select", q.Select)
	}
}

func (p *problems) key(at string, q *Question) {
	switch {
	case q.Key == "" && q.Type == QuestionNote:
		return
	case !keyFormat.MatchString(q.Key):
		p.bad(at+".key", "use small letters, digits and underscores, and don't start with a digit")
	case p.keys[q.Key]:
		p.bad(at+".key", "another question or hidden field has the key %s", q.Key)
	}
	p.keys[q.Key] = true
	if q.Type == QuestionNote && q.Required {
		p.bad(at+".required", "a note asks nothing")
	}
}

func (p *problems) options(at string, s *Select) {
	p.tags(at, s)
	ids := map[string]bool{}
	for k := range s.Options {
		option := &s.Options[k]
		at := fmt.Sprintf("%s.options[%d]", at, k)
		p.tags(at, option)
		if ids[option.ID] {
			p.bad(at+".id", "another option has the id %s", option.ID)
		}
		ids[option.ID] = true
	}
}

// each goes through the questions in order, saying where each one is.
func (d *Definition) each(do func(at string, q *Question)) {
	for i := range d.Pages {
		for j := range d.Pages[i].Questions {
			do(fmt.Sprintf("pages[%d].questions[%d]", i, j), &d.Pages[i].Questions[j])
		}
	}
}

// Asks says if there is anything to answer.
func (d *Definition) Asks() bool {
	asks := false
	d.each(func(_ string, q *Question) { asks = asks || q.Type != QuestionNote })
	return asks
}

// Images are the pictures it shows, with where each one is.
func (d *Definition) Images() map[string]*Image {
	out := map[string]*Image{}
	d.each(func(at string, q *Question) {
		if q.Image != nil {
			out[at+".image"] = q.Image
		}
	})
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
	texts := []QuestionType{QuestionText, QuestionLongText}
	switch {
	case slices.Contains(texts, q.Type) && slices.Contains(texts, other.Type):
		return true
	case q.Type != other.Type:
		return false
	case q.Select != nil:
		return q.Select.Multiple == other.Select.Multiple
	case q.Scale != nil:
		return q.Scale.Min == other.Scale.Min && q.Scale.Max == other.Scale.Max
	}
	return true
}
