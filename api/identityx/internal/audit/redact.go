package audit

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Redacted replaces a value the action doesn't allow. The key stays, so the
// entry still says the field was set or changed.
const Redacted = "[redacted]"

// maxValue bounds a stored string, in runes.
const maxValue = 300

// taxID matches the shape of a CPF or a CNPJ (the alphanumeric one too).
// Allowed fields never hold one by design, but some hold what a person
// typed, and a sole trader's business name in Brazil often ends in a CPF.
var taxID = regexp.MustCompile(`(?i)\b(?:\d{3}\.?\d{3}\.?\d{3}[-/ ]?\d{2}|[0-9A-Z]{2}\.?[0-9A-Z]{3}\.?[0-9A-Z]{3}/?[0-9A-Z]{4}-?\d{2})\b`)

// changes keeps the keys whose value differs between before and after, or
// all of them when there is only one side. Fields don't need comparing at
// the call site.
func changes(before, after Fields) (Fields, Fields) {
	if before == nil || after == nil {
		return before, after
	}
	b, a := Fields{}, Fields{}
	for k, v := range before {
		w, ok := after[k]
		if !ok || !reflect.DeepEqual(v, w) {
			b[k] = v
		}
	}
	for k, w := range after {
		v, ok := before[k]
		if !ok || !reflect.DeepEqual(v, w) {
			a[k] = w
		}
	}
	return b, a
}

// redact is the stored form of fields: an allowed plain value as itself, a
// nil as null, anything else as Redacted. Nil for no fields.
func redact(fields Fields, allowed []string) (*json.RawMessage, error) {
	if len(fields) == 0 {
		return nil, nil //nolint:nilnil // no fields is a null column, not an error
	}
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		plain, ok := plainValue(v)
		if plain != nil && (!ok || !slices.Contains(allowed, k)) {
			plain = Redacted
		}
		out[k] = plain
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("encode audit fields: %w", err)
	}
	return new(json.RawMessage(raw)), nil
}

// plainValue unwraps v to a plain JSON value. Not ok: v is a document (a
// struct, a map, raw JSON), which could carry anything.
func plainValue(v any) (plain any, ok bool) {
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, true
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return nil, true
	}
	switch t := rv.Interface().(type) {
	case time.Time:
		return t.UTC(), true
	case fmt.Stringer: // an id
		if rv.Kind() == reflect.Array {
			return t.String(), true
		}
	}
	switch rv.Kind() {
	case reflect.String:
		return cleanText(rv.String()), true
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Interface(), true
	default:
		return Redacted, false
	}
}

func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = taxID.ReplaceAllString(s, Redacted)
	if runes := []rune(s); len(runes) > maxValue {
		s = string(runes[:maxValue]) + "…"
	}
	return s
}
