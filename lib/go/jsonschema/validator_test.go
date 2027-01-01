package jsonschema

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/TrieOH/ts/kit/fielderr"
)

func TestInvalidErrorNamesEachField(t *testing.T) {
	schema := json.RawMessage(`{
		"type": "object", "required": ["name"], "additionalProperties": false,
		"properties": {
			"name": {"type": "string"},
			"bio": {"type": "string"},
			"home": {"type": "object", "required": ["city"]},
			"tags": {"type": "array", "items": {"type": "string"}}
		}
	}`)
	err := Validate(schema, json.RawMessage(`{"bio": 5, "home": {}, "tags": ["a", 1], "nickname": "Ana"}`))

	invalid, ok := errors.AsType[*InvalidError](err)
	if !ok {
		t.Fatalf("got %v", err)
	}
	got := invalid.Fields("profile")
	slices.SortFunc(got, func(a, b fielderr.Field) int { return strings.Compare(a.Field, b.Field) })
	want := []fielderr.Field{
		{Field: "profile.bio", Message: "got number, want string"},
		{Field: "profile.home.city", Message: "it's required"},
		{Field: "profile.name", Message: "it's required"},
		{Field: "profile.nickname", Message: "the schema has no such field"},
		{Field: "profile.tags.1", Message: "got number, want string"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
