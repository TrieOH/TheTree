package jsonschema

import (
	"encoding/json"
	"testing"
)

var benchProfileSchema = json.RawMessage(`{
	"$schema": "https://json-schema.org/draft/2020-12/schema",
	"type": "object",
	"required": ["display_name", "bio", "role"],
	"properties": {
		"display_name": {"type": "string", "minLength": 2, "maxLength": 80},
		"bio": {"type": "string", "maxLength": 500},
		"role": {"type": "string", "enum": ["attendee", "speaker", "organizer", "sponsor"]},
		"website": {"type": "string", "format": "uri"},
		"age": {"type": "integer", "minimum": 13, "maximum": 120},
		"tags": {"type": "array", "items": {"type": "string"}, "maxItems": 10}
	},
	"additionalProperties": false
}`)

var benchProfileInstance = json.RawMessage(`{
	"display_name": "Ada Lovelace",
	"bio": "First programmer and analytical engine enthusiast.",
	"role": "speaker",
	"website": "https://trieoh.com",
	"age": 36,
	"tags": ["go", "postgres", "perf"]
}`)

func TestValidate_CachesSchemaAndRejectsInvalid(t *testing.T) {
	// First call compiles + caches; second hits the cache.
	for i := range 3 {
		err := Validate(benchProfileSchema, benchProfileInstance)
		if err != nil {
			t.Fatalf("valid instance attempt %d failed: %v", i, err)
		}
	}

	invalid := json.RawMessage(`{"display_name":"A","bio":"hi","role":"unknown"}`)
	err := Validate(benchProfileSchema, invalid)
	if err == nil {
		t.Fatal("expected validation error for invalid instance, got nil")
	}

	badSchema := json.RawMessage(`{"type": 123}`)
	err = Validate(badSchema, benchProfileInstance)
	if err == nil {
		t.Fatal("expected compile error for invalid schema, got nil")
	}
}

func BenchmarkValidate(b *testing.B) {
	err := Validate(benchProfileSchema, benchProfileInstance)
	if err != nil {
		b.Fatalf("Validate: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		err := Validate(benchProfileSchema, benchProfileInstance)
		if err != nil {
			b.Fatal(err)
		}
	}
}
