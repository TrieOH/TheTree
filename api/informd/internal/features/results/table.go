package results

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"strings"
	"time"
	"uuid"

	"Informd/models"
)

// table writes the CSV, with a column for each question.
type table struct {
	out       bytes.Buffer
	csv       *csv.Writer
	questions []*models.Question
	hidden    []string
}

// fixed are the columns every form has.
var fixed = []string{"id", "version", "sent_at", "edited_at", "corrected_at", "respondent_kind", "respondent_id", "respondent_name", "respondent_email", "email", "tags"}

func newTable(questions []*models.Question, hidden []string) *table {
	t := &table{questions: questions, hidden: hidden}
	t.out.WriteString("\ufeff") // or Excel gets the accents wrong
	t.csv = csv.NewWriter(&t.out)
	row := append(make([]string, 0, len(fixed)+len(hidden)+len(questions)), fixed...)
	for _, key := range hidden {
		row = append(row, safe(key))
	}
	for _, q := range questions {
		row = append(row, safe(q.Title))
	}
	t.write(row)
	return t
}

// response writes one, as the version it answered reads.
func (t *table) response(r *models.Response, answered *models.Definition, tagged []models.Tag, files map[uuid.UUID]string) {
	who := models.Respondent{}
	if r.Respondent != nil {
		who = *r.Respondent
	}
	names := make([]string, len(tagged))
	for i, tag := range tagged {
		names[i] = tag.Name
	}
	row := []string{
		r.ID.String(), strconv.Itoa(r.Version), date(r.FinishedAt), date(r.EditedAt), date(r.CorrectedAt),
		string(who.Kind), safe(who.ID), safe(text(who.Name)), safe(text(who.Email)), safe(text(r.Email)), safe(strings.Join(names, ", ")),
	}
	for _, key := range t.hidden {
		row = append(row, safe(r.Hidden[key]))
	}
	questions := answered.Questions()
	for _, column := range t.questions {
		answer, ok := r.Answers[column.ID]
		q := questions[column.ID]
		switch {
		case !ok || q == nil:
			row = append(row, "")
		case q.IsNumber():
			row = append(row, string(answer)) // -5 is no formula
		default:
			row = append(row, safe(q.Readable(answer, files)))
		}
	}
	t.write(row)
}

func (t *table) write(row []string) { _ = t.csv.Write(row) } // a buffer never fails

func (t *table) done() *bytes.Buffer {
	t.csv.Flush()
	return &t.out
}

// safe is a text that no spreadsheet runs: one that starts like a formula
// would be, and anybody can answer a form.
func safe(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func date(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
