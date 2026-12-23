package models

import "encoding/json"

// PatchField is an optional field of a PATCH body. It tells a field the
// request leaves out, which keeps its value, from one sent as null, which is
// cleared; a plain pointer is nil for both.
//
// In the spec, give the property `x-go-type: models.PatchField[string]` and
// `x-go-type-skip-optional-pointer: true`: behind a pointer, null would never
// reach UnmarshalJSON.
type PatchField[T any] struct {
	sent  bool
	value *T
}

func (f *PatchField[T]) UnmarshalJSON(data []byte) error {
	f.sent = true
	return json.Unmarshal(data, &f.value)
}

// Or is the field's value after the PATCH, given the current one.
func (f PatchField[T]) Or(current *T) *T {
	if !f.sent {
		return current
	}
	return f.value
}
