package models

import (
	"encoding/json"
	"strings"
	"uuid"
)

// Readable is an answer as a person reads it: the options by what they say,
// and several in one line. names are the files' names, by ID.
func (q *Question) Readable(raw json.RawMessage, names map[uuid.UUID]string) string {
	switch v := decoded(raw).(type) {
	case nil:
		return ""
	case string:
		return q.label(v, names)
	case bool:
		if v {
			return "Yes"
		}
		return "No"
	case []any:
		parts := make([]string, 0, len(v))
		for _, one := range v {
			parts = append(parts, q.one(one, names))
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		return q.one(v, names)
	default:
		return string(raw)
	}
}

func (q *Question) one(v any, names map[uuid.UUID]string) string {
	switch v := v.(type) {
	case string:
		return q.label(v, names)
	case map[string]any:
		other, _ := v["other"].(string)
		return other
	default:
		return ""
	}
}

func (q *Question) label(v string, names map[uuid.UUID]string) string {
	if q.Select != nil {
		for i := range q.Select.Options {
			if q.Select.Options[i].ID == v {
				return q.Select.Options[i].Label
			}
		}
	}
	if q.Type == QuestionFile {
		id, err := uuid.Parse(v)
		if err == nil && names[id] != "" {
			return names[id]
		}
	}
	return v
}

// IsNumber says if its answers are numbers.
func (q *Question) IsNumber() bool {
	return q.Type == QuestionInteger || q.Type == QuestionNumber || q.Scale != nil
}
