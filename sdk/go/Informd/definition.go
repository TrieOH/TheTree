package informd

import (
	"encoding/json"
	"uuid"
)

// What a form asks: its pages, in order.
type Definition struct {
	Pages  []FormPage    `json:"pages"`
	Hidden []HiddenField `json:"hidden,omitempty"`
}

// A page of a form.
type FormPage struct {
	// Leave it out for a new page.
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	Description *string   `json:"description,omitempty"`
	// In order.
	Questions []Question `json:"questions"`
	// Ways out that depend on an answer. The first one that is true counts.
	Paths []Path `json:"paths,omitempty"`
	// Where to go when no path is true. Left out, it's the page after this
	// one, or the end.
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

// A question, or with the type `note` a text or a picture between them. Its ID
// and its options' IDs stay the same between versions, which is what keeps its
// answers together.
type Question struct {
	// Leave it out for a new question.
	ID uuid.UUID `json:"id"`
	// A name for apps to know the question by, unique in the form: small
	// letters, digits and underscores. A note needs none.
	Key         string       `json:"key"`
	Title       string       `json:"title"`
	Description *string      `json:"description,omitempty"`
	Type        QuestionType `json:"type"`
	Required    bool         `json:"required"`
	Placeholder *string      `json:"placeholder,omitempty"`
	Limits      *Limits      `json:"limits,omitempty"`
	// The answer that is there to begin with.
	Default *json.RawMessage `json:"default,omitempty"`
	// Needed when `type` is `select`, and only then.
	Select *Select `json:"select,omitempty"`
	// Needed when `type` is `rating` or `scale`, and only then.
	Scale *Scale `json:"scale,omitempty"`
	// What a `file` question takes.
	Files *FileRules `json:"files,omitempty"`
	// A picture to show with it.
	Image *Image `json:"image,omitempty"`
	// When to ask it. Left out, always.
	ShowIf *ShowIf `json:"show_if,omitempty"`
}

// How long a text can be, how large a number, or how many options can be
// chosen when a select takes several.
type Limits struct {
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
}

// How a select question looks and what it offers.
type Select struct {
	// If more than one option can be chosen.
	Multiple bool          `json:"multiple"`
	Display  SelectDisplay `json:"display"`
	Options  []Option      `json:"options"`
	// If people can write an option of their own. It's answered as
	// `{"other": "what they wrote"}`, in the place of an option's ID.
	AllowOther bool `json:"allow_other,omitempty"`
}

type SelectDisplay string

const (
	DisplayList     SelectDisplay = "list"
	DisplayDropdown SelectDisplay = "dropdown"
)

// The numbers of a rating, which goes from 1 and is shown as stars, or of a
// scale, like 0 to 10.
type Scale struct {
	// 0 or 1, and 1 for a rating.
	Min int `json:"min"`
	Max int `json:"max"`
	// What the lowest number means.
	MinLabel *string `json:"min_label,omitempty"`
	// What the highest number means.
	MaxLabel *string `json:"max_label,omitempty"`
}

// One option of a select question.
type Option struct {
	// What an answer holds. Choose your own, or leave it out for a new one.
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Where to go after a page: another page further on, or the end. Exactly
// one of them.
type Destination struct {
	PageID *uuid.UUID `json:"page_id,omitempty"`
	// True to finish the form.
	End bool `json:"end,omitempty"`
}

// A way out of a page that depends on an answer.
type Path struct {
	When Condition   `json:"when"`
	GoTo Destination `json:"go_to"`
}

// When a question shows. It's about earlier questions, on the same page or
// before. A question that isn't shown isn't asked, so it's never required.
type ShowIf struct {
	// If all the conditions have to be true, or any of them.
	Match      Match       `json:"match"`
	Conditions []Condition `json:"conditions"`
}

type Match string

const (
	MatchAll Match = "all"
	MatchAny Match = "any"
)

type ConditionOp string

const (
	OpIs          ConditionOp = "is"
	OpIsNot       ConditionOp = "is_not"
	OpAtLeast     ConditionOp = "at_least"
	OpAtMost      ConditionOp = "at_most"
	OpAnswered    ConditionOp = "answered"
	OpNotAnswered ConditionOp = "not_answered"
)

// Something about an earlier answer that is true or not.
type Condition struct {
	QuestionID uuid.UUID `json:"question_id"`
	// `is` and `is_not` compare with any of `values`. In a select with
	// several answers, `is` is true when one of them was chosen. `at_least`
	// and `at_most` are for numbers.
	Op ConditionOp `json:"op"`
	// Written like answers: an option's ID, a number, true or false.
	// `answered` and `not_answered` have none.
	Values []json.RawMessage `json:"values,omitempty"`
}

// What a file question takes. Left out, it's one file of any kind, up to 10
// MB.
type FileRules struct {
	// How many files, 1 if left out.
	MaxFiles int `json:"max_files,omitempty"`
	// How large each one can be, 10 if left out.
	MaxMegabytes int `json:"max_megabytes,omitempty"`
	// Any kind, if left out.
	Kinds []FileKind `json:"kinds,omitempty"`
}

// `image` is a JPEG, PNG, WebP, GIF or HEIC. `document`, `spreadsheet` and
// `presentation` are those of Microsoft Office and OpenDocument, and plain
// text or CSV.
type FileKind string

const (
	FileImage        FileKind = "image"
	FilePDF          FileKind = "pdf"
	FileDocument     FileKind = "document"
	FileSpreadsheet  FileKind = "spreadsheet"
	FilePresentation FileKind = "presentation"
	FileAudio        FileKind = "audio"
	FileVideo        FileKind = "video"
	FileArchive      FileKind = "archive"
)

// A picture next to a question or a note.
type Image struct {
	// What uploading it gave.
	ID uuid.UUID `json:"id"`
	// What it shows, for who can't see it.
	Alt string `json:"alt"`
	// Where to load it from, for a day. Leave it out when saving.
	URL string `json:"url,omitempty"`
}

// Something that comes with the link and nobody is asked, like where it was
// shared. Whoever answers can change it, so it proves nothing.
type HiddenField struct {
	// How the link and the response call it. No question has the same key.
	Key string `json:"key"`
}

// What a form's people are working on. Nobody else sees it until it's
// published.
type Draft struct {
	Definition

	// Goes up with every save.
	Revision int `json:"revision"`
}
