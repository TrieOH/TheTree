package models

import (
	"encoding/json"
	"slices"
	"time"
	"uuid"
)

// @ A form's responses put together.
type FormResults struct {
	Responses int `json:"responses"`
	// @ When the first and the last of them were sent.
	FirstAt *time.Time `json:"first_at"`
	LastAt  *time.Time `json:"last_at"`
	// @ How many were sent each day, in UTC. Days without any are left out.
	Days []DayCount `json:"days"`
	// @ As the newest version has them, and then the ones only older versions
	// @ had.
	Questions []QuestionResults `json:"questions"`
}

type DayCount struct {
	Day       string `json:"day"       example:"2026-12-28"`
	Responses int    `json:"responses"`
}

// @ All the answers to one question.
type QuestionResults struct {
	ID    uuid.UUID    `json:"id"`
	Key   string       `json:"key"`
	Title string       `json:"title"`
	Type  QuestionType `json:"type"`
	// @ If the newest version doesn't ask it any more.
	Removed bool `json:"removed"`
	// @ How many responses answered it.
	Answered int `json:"answered"`
	// @ How often each answer was given. Only for selects, yes or no, ratings
	// @ and scales, with the ones nobody chose too.
	Choices []ChoiceCount `json:"choices"`
	// @ How many wrote an option of their own.
	Others int `json:"others"`
	// @ Only for numbers, ratings and scales, once someone answered.
	Numbers *NumberResults `json:"numbers"`
	// @ The newest texts, up to 10, also the options people wrote themselves.
	Latest []string `json:"latest"`
}

type ChoiceCount struct {
	// @ What the answer holds, like an option's ID.
	Answer    string `json:"answer"    example:"ai"`
	Label     string `json:"label"     example:"Artificial intelligence"`
	Responses int    `json:"responses"`
}

type NumberResults struct {
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Average float64 `json:"average"`
}

// latestTexts is how many texts the results of a question show.
const latestTexts = 10

// Asked are the questions of a form's versions, without repeating any. The
// versions come the newest first, and each question is as the newest one has
// it.
func Asked(versions []FormVersion) (questions []*Question, removed map[uuid.UUID]bool) {
	seen := map[uuid.UUID]bool{}
	removed = map[uuid.UUID]bool{}
	for i := range versions {
		versions[i].Definition.each(func(_ string, q *Question) {
			if q.Type == QuestionNote || seen[q.ID] {
				return
			}
			seen[q.ID], removed[q.ID] = true, i > 0
			questions = append(questions, q)
		})
	}
	return questions, removed
}

// ResultsOf starts with no responses. The versions come the newest first.
func ResultsOf(versions []FormVersion) *FormResults {
	r := &FormResults{Days: []DayCount{}, Questions: []QuestionResults{}}
	questions, removed := Asked(versions)
	for _, q := range questions {
		r.Questions = append(r.Questions, QuestionResults{
			ID: q.ID, Key: q.Key, Title: q.Title, Type: q.Type, Removed: removed[q.ID], Choices: q.choices(), Latest: []string{},
		})
	}
	return r
}

// choices are the answers that can be counted, with none given yet.
func (q *Question) choices() []ChoiceCount {
	out := []ChoiceCount{}
	switch {
	case q.Type == QuestionBoolean:
		out = append(out, ChoiceCount{Answer: "true", Label: "Yes"}, ChoiceCount{Answer: "false", Label: "No"})
	case q.Select != nil:
		for _, option := range q.Select.Options {
			out = append(out, ChoiceCount{Answer: option.ID, Label: option.Label})
		}
	case q.Scale != nil:
		for n := q.Scale.Min; n <= q.Scale.Max; n++ {
			raw, _ := json.Marshal(n)
			out = append(out, ChoiceCount{Answer: string(raw), Label: string(raw)})
		}
	}
	return out
}

// Add counts one more response. They come the newest first, and answered is
// the version it answers.
func (r *FormResults) Add(response *Response, answered *Definition) {
	r.Responses++
	if at := response.FinishedAt; at != nil {
		if r.FirstAt == nil || at.Before(*r.FirstAt) {
			r.FirstAt = at
		}
		if r.LastAt == nil || at.After(*r.LastAt) {
			r.LastAt = at
		}
		day := at.UTC().Format(time.DateOnly)
		i, found := slices.BinarySearchFunc(r.Days, day, func(d DayCount, day string) int {
			switch {
			case d.Day < day:
				return -1
			case d.Day > day:
				return 1
			}
			return 0
		})
		if !found {
			r.Days = slices.Insert(r.Days, i, DayCount{Day: day})
		}
		r.Days[i].Responses++
	}
	questions := answered.Questions()
	for i := range r.Questions {
		answer, ok := response.Answers[r.Questions[i].ID]
		if ok && questions[r.Questions[i].ID] != nil {
			r.Questions[i].add(questions[r.Questions[i].ID], answer)
		}
	}
}

// add counts one more answer to q, the question as it was asked.
func (r *QuestionResults) add(q *Question, answer json.RawMessage) {
	r.Answered++
	switch v := decoded(answer).(type) {
	case []any:
		if q.Type == QuestionSelect {
			for _, one := range v {
				r.chosen(q, one)
			}
		}
	case string:
		switch q.Type { //nolint:exhaustive // nothing else can be counted or shown
		case QuestionSelect:
			r.chosen(q, v)
		case QuestionText, QuestionLongText:
			r.wrote(v)
		}
	default:
		r.chosen(q, v)
	}
}

// chosen counts an answer that is one of a few, or a number.
func (r *QuestionResults) chosen(q *Question, v any) {
	var answer string
	switch v := v.(type) {
	case string:
		answer = v
	case map[string]any:
		other, _ := v["other"].(string)
		r.Others++
		r.wrote(other)
		return
	default:
		raw, _ := json.Marshal(v)
		answer = string(raw)
		var number float64
		if json.Unmarshal(raw, &number) == nil {
			r.number(number)
		}
	}
	i := slices.IndexFunc(r.Choices, func(c ChoiceCount) bool { return c.Answer == answer })
	if i < 0 {
		if q.Select == nil {
			return // a number that isn't one of a few
		}
		// An option the newest version doesn't have any more.
		r.Choices = append(r.Choices, ChoiceCount{Answer: answer, Label: q.label(answer, nil)})
		i = len(r.Choices) - 1
	}
	r.Choices[i].Responses++
}

func (r *QuestionResults) wrote(text string) {
	if len(r.Latest) < latestTexts {
		r.Latest = append(r.Latest, text)
	}
}

func (r *QuestionResults) number(n float64) {
	if r.Numbers == nil {
		r.Numbers = &NumberResults{Min: n, Max: n}
	}
	// Only numbers are counted in a question of numbers, so all of its answers
	// are in the average.
	r.Numbers.Min, r.Numbers.Max = min(r.Numbers.Min, n), max(r.Numbers.Max, n)
	r.Numbers.Average += (n - r.Numbers.Average) / float64(r.Answered)
}
