package models

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/types"
	"github.com/TrieOH/ts/kit/validator"
)

const (
	// maxText is the longest answer, when the question doesn't say.
	maxText = 10_000
	// maxOther is the longest option of someone's own.
	maxOther = 500
	// maxExact is the largest whole number JSON keeps exact everywhere.
	maxExact = 1 << 53
)

// Answers are what someone answered, by the question's ID.
type Answers map[uuid.UUID]json.RawMessage

// Same says if both hold the same answers.
func (a Answers) Same(b Answers) bool {
	return maps.EqualFunc(a, b, func(x, y json.RawMessage) bool { return reflect.DeepEqual(decoded(x), decoded(y)) })
}

// CheckAnswers follows the form with some answers. It gives the ones that
// count, each in its one form, and what is wrong with them. Answers to
// questions the way doesn't go through are left out.
func (d *Definition) CheckAnswers(answers Answers) (Way, []fielderr.Field) {
	var problems []fielderr.Field
	bad := func(id uuid.UUID, message string) {
		problems = append(problems, fielderr.Field{Field: "answers." + id.String(), Message: message})
	}
	questions := d.Questions()
	clean := make(Answers, len(answers))
	for id, raw := range answers {
		q := questions[id]
		if q == nil || q.Type == QuestionNote {
			bad(id, "this version of the form has no such question")
			continue
		}
		if blank(raw) {
			continue
		}
		value, err := q.check(raw)
		if err != nil {
			value = raw // it may still decide the way, and only counts if it's on it
		}
		clean[id] = value
	}
	way := d.Follow(clean)
	for _, page := range way.Pages {
		for i := range page.Questions {
			q := &page.Questions[i]
			if way.Asked[q.ID] == nil {
				continue
			}
			answer, answered := way.Answers[q.ID]
			if !answered {
				if q.Required {
					bad(q.ID, "this question needs an answer")
				}
				continue
			}
			_, err := q.check(answer)
			if err != nil {
				bad(q.ID, err.Error())
			}
		}
	}
	slices.SortStableFunc(problems, func(a, b fielderr.Field) int { return strings.Compare(a.Field, b.Field) })
	return way, problems
}

// blank is an answer that says nothing.
func blank(raw json.RawMessage) bool {
	switch v := decoded(raw).(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == ""
	case []any:
		return len(v) == 0
	default:
		return false
	}
}

var (
	errNotText     = errors.New("the answer has to be a text")
	errNotEmail    = errors.New("that isn't an email address")
	errNotPhone    = errors.New("that isn't a phone number")
	errNotURL      = errors.New("that isn't a web address; it starts with http:// or https://")
	errNotNumber   = errors.New("the answer has to be a number")
	errNotWhole    = errors.New("the answer has to be a whole number")
	errNotBoolean  = errors.New("the answer has to be true or false")
	errNotDate     = errors.New("the answer has to be a date, like 2026-12-28")
	errNotTime     = errors.New("the answer has to be a time, like 14:30")
	errNotDatetime = errors.New("the answer has to be a date and time with its zone, like 2026-12-28T14:30:00-03:00")
	errNotOption   = errors.New("choose one of the options")
	errNotCPF      = errors.New("that isn't a CPF")
	errOffScale    = errors.New("choose a number on the scale")
	errTwice       = errors.New("the same option was chosen twice")
	errNotFiles    = errors.New("upload the files first, and answer with a list of their ids")
)

var phone = regexp.MustCompile(`^\+?[0-9][0-9 ().-]{5,24}[0-9]$`)

// check gives an answer in its one form, or what is wrong with it.
func (q *Question) check(raw json.RawMessage) (json.RawMessage, error) {
	switch q.Type {
	case QuestionInteger, QuestionNumber:
		return q.checkNumber(raw)
	case QuestionBoolean:
		var v bool
		return parsed(raw, &v, errNotBoolean)
	case QuestionRating, QuestionScale:
		var number int
		value, err := parsed(raw, &number, errOffScale)
		if err == nil && (number < q.Scale.Min || number > q.Scale.Max) {
			err = errOffScale
		}
		return value, err
	case QuestionSelect:
		return q.checkSelect(raw)
	case QuestionFile:
		return q.checkFiles(raw)
	default:
		return q.checkText(raw)
	}
}

// parsed is raw written again, once it was read as what v is.
func parsed(raw json.RawMessage, v any, otherwise error) (json.RawMessage, error) {
	err := json.Unmarshal(raw, v)
	if err != nil {
		return nil, otherwise
	}
	return json.Marshal(v)
}

func (q *Question) checkText(raw json.RawMessage) (json.RawMessage, error) {
	var text string
	err := json.Unmarshal(raw, &text)
	if err != nil {
		return nil, errNotText
	}
	text = types.Clean(text)
	ok, otherwise := true, error(nil)
	switch q.Type { //nolint:exhaustive // the others aren't texts
	case QuestionEmail:
		var email types.Email
		email, ok = types.ParseEmail(text)
		text, otherwise = string(email), errNotEmail
	case QuestionCPF:
		id, err := types.ParseTaxID(text)
		ok, otherwise = err == nil && id.Type() == types.CPF, errNotCPF
		text = id.Reveal()
	case QuestionPhone:
		ok, otherwise = phone.MatchString(text), errNotPhone
	case QuestionURL:
		ok = validator.Validate(struct{ U *types.URL }{new(types.URL(text))}) == nil
		otherwise = errNotURL
	case QuestionDate:
		_, err = time.Parse(time.DateOnly, text)
		ok, otherwise = err == nil, errNotDate
	case QuestionTime:
		_, err = time.Parse("15:04", text)
		ok, otherwise = err == nil, errNotTime
	case QuestionDatetime:
		_, err = time.Parse(time.RFC3339, text)
		ok, otherwise = err == nil, errNotDatetime
	case QuestionText, QuestionLongText:
		err = q.inLimits(float64(utf8.RuneCountInString(text)), maxText, "characters")
		ok, otherwise = err == nil, err
	}
	if !ok {
		return nil, otherwise
	}
	return json.Marshal(text)
}

func (q *Question) checkNumber(raw json.RawMessage) (json.RawMessage, error) {
	var number float64
	err := json.Unmarshal(raw, &number)
	if err != nil {
		return nil, errNotNumber
	}
	if q.Type == QuestionInteger && (number != math.Trunc(number) || math.Abs(number) > maxExact) {
		return nil, errNotWhole
	}
	err = q.inLimits(number, math.Inf(1), "")
	if err != nil {
		return nil, err
	}
	return bytes.TrimSpace(raw), nil // as it was written: 0.10 stays 0.10
}

func (q *Question) checkSelect(raw json.RawMessage) (json.RawMessage, error) {
	if !q.Select.Multiple {
		return q.checkOption(raw)
	}
	var chosen []json.RawMessage
	err := json.Unmarshal(raw, &chosen)
	if err != nil {
		return nil, errNotOption
	}
	for i := range chosen {
		chosen[i], err = q.checkOption(chosen[i])
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(chosen[:i], func(before json.RawMessage) bool { return bytes.Equal(before, chosen[i]) }) {
			return nil, errTwice
		}
	}
	err = q.inLimits(float64(len(chosen)), math.Inf(1), "options")
	if err != nil {
		return nil, err
	}
	return json.Marshal(chosen)
}

// checkFiles only looks at the list. If the files are there is up to whoever
// can read the storage.
func (q *Question) checkFiles(raw json.RawMessage) (json.RawMessage, error) {
	var ids []uuid.UUID
	err := json.Unmarshal(raw, &ids)
	if err != nil {
		return nil, errNotFiles
	}
	if len(ids) > q.Files.maxFiles() {
		return nil, fmt.Errorf("the most is %d files", q.Files.maxFiles())
	}
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return nil, errNotFiles
		}
	}
	return json.Marshal(ids)
}

// checkOption is one option's ID, or what someone wrote themselves.
func (q *Question) checkOption(raw json.RawMessage) (json.RawMessage, error) {
	var id string
	err := json.Unmarshal(raw, &id)
	if err == nil {
		if !slices.ContainsFunc(q.Select.Options, func(o Option) bool { return o.ID == id }) {
			return nil, errNotOption
		}
		return json.Marshal(id)
	}
	var own struct {
		Other string `json:"other"`
	}
	err = json.Unmarshal(raw, &own)
	own.Other = types.Clean(own.Other)
	if err != nil || !q.Select.AllowOther || own.Other == "" || utf8.RuneCountInString(own.Other) > maxOther {
		return nil, errNotOption
	}
	return json.Marshal(own)
}

// inLimits holds a size to the question's limits, and to most when it has none.
func (q *Question) inLimits(size, most float64, of string) error {
	least := math.Inf(-1)
	if q.Limits != nil && q.Limits.Min != nil {
		least = *q.Limits.Min
	}
	if q.Limits != nil && q.Limits.Max != nil {
		most = *q.Limits.Max
	}
	switch {
	case size < least:
		return errors.New(strings.TrimSpace(fmt.Sprintf("the least is %v %s", least, of)))
	case size > most:
		return errors.New(strings.TrimSpace(fmt.Sprintf("the most is %v %s", most, of)))
	}
	return nil
}

// limitProblem is what is wrong with a question's own limits, "" when nothing.
func (q *Question) limitProblem() string {
	if q.Limits == nil {
		return ""
	}
	low, high := q.Limits.Min, q.Limits.Max
	if low != nil && high != nil && *low > *high {
		return "min is over max"
	}
	switch {
	case q.Type == QuestionInteger || q.Type == QuestionNumber:
		return ""
	case q.Type == QuestionSelect && q.Select != nil && q.Select.Multiple:
		if low != nil && *low > float64(len(q.Select.Options)) {
			return "there aren't that many options"
		}
	case q.Type == QuestionText || q.Type == QuestionLongText:
		if high != nil && *high > maxText {
			return fmt.Sprintf("a text can have up to %d characters", maxText)
		}
	default:
		return "only texts, numbers and selects with several answers have limits"
	}
	for _, limit := range []*float64{low, high} {
		if limit != nil && (*limit < 0 || *limit != math.Trunc(*limit)) {
			return "it has to be a whole number, from 0"
		}
	}
	return ""
}

// @ The body of checkAnswers and checkDraft.
type CheckAnswersInput struct {
	// @ The version that is being answered. Left out, it's the current one. A
	// @ draft has none.
	Version *int    `json:"version"`
	Answers Answers `json:"answers" validate:"required"`
	// @ The page the person is on. Problems on pages after it are left out,
	// @ because they didn't get there yet.
	PageID *uuid.UUID `json:"page_id"`
}

// @ What Informd makes of some answers.
type AnswerCheck struct {
	// @ The pages these answers lead through, in order.
	PageIDs []uuid.UUID `json:"page_ids"`
	// @ The questions that show on them. Hide any other.
	QuestionIDs []uuid.UUID `json:"question_ids"`
	// @ Where to go from `page_id`. Null at the end, or without a `page_id`.
	NextPageID *uuid.UUID `json:"next_page_id"`
	// @ What has to be fixed. The field is `answers.` and the question's ID.
	Problems []AnswerProblem `json:"problems"`
}

type AnswerProblem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Check is how someone's answers are doing, while they are still at it.
func (d *Definition) Check(answers Answers, on *uuid.UUID) AnswerCheck {
	way, problems := d.CheckAnswers(answers)
	check := AnswerCheck{PageIDs: []uuid.UUID{}, QuestionIDs: []uuid.UUID{}, Problems: []AnswerProblem{}}
	later := map[string]bool{} // questions on pages after the one they are on
	past := false
	for i, page := range way.Pages {
		check.PageIDs = append(check.PageIDs, page.ID)
		for j := range page.Questions {
			id := page.Questions[j].ID
			if way.Asked[id] != nil {
				check.QuestionIDs = append(check.QuestionIDs, id)
			}
			later["answers."+id.String()] = past
		}
		if on != nil && page.ID == *on {
			past = true
			if i+1 < len(way.Pages) {
				check.NextPageID = &way.Pages[i+1].ID
			}
		}
	}
	for _, p := range problems {
		if !later[p.Field] {
			check.Problems = append(check.Problems, AnswerProblem{Field: p.Field, Message: p.Message})
		}
	}
	return check
}
