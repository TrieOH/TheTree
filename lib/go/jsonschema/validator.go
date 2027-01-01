// Package jsonschema provides generic JSON Schema validation for any JSON instance.
package jsonschema

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

const maxCachedSchemas = 512

var (
	schemaCacheMu sync.RWMutex
	schemaCache   = make(map[[32]byte]*jsonschema.Schema)
)

// Validate validates an instance JSON document against a JSON Schema document.
// Returns nil if valid, or an *InvalidError with each field that isn't.
// An empty or null schema skips validation (passthrough).
func Validate(schema, instance json.RawMessage) error {
	if len(schema) == 0 || bytes.Equal(schema, []byte("{}")) || bytes.Equal(schema, []byte("null")) {
		return nil
	}

	sch, err := compileCached(schema)
	if err != nil {
		return err
	}

	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(instance))
	if err != nil {
		return fmt.Errorf("invalid instance json: %w", err)
	}

	err = sch.Validate(inst)
	if broken, ok := errors.AsType[*jsonschema.ValidationError](err); ok {
		invalid := &InvalidError{}
		invalid.add(broken)
		return invalid
	}
	return err
}

func compileCached(schema json.RawMessage) (*jsonschema.Schema, error) {
	key := sha256.Sum256(schema)

	schemaCacheMu.RLock()
	cached, ok := schemaCache[key]
	schemaCacheMu.RUnlock()
	if ok {
		return cached, nil
	}

	schemaDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		return nil, fmt.Errorf("invalid schema json: %w", err)
	}

	c := jsonschema.NewCompiler()
	err = c.AddResource("schema.json", schemaDoc)
	if err != nil {
		return nil, fmt.Errorf("invalid schema: %w", err)
	}

	sch, err := c.Compile("schema.json")
	if err != nil {
		return nil, fmt.Errorf("invalid schema: %w", err)
	}

	schemaCacheMu.Lock()
	if len(schemaCache) >= maxCachedSchemas {
		clear(schemaCache)
	}
	schemaCache[key] = sch
	schemaCacheMu.Unlock()

	return sch, nil
}

// InvalidError is an instance that breaks its schema.
type InvalidError struct{ problems []problem }

type problem struct {
	path    []string
	message string
}

func (e *InvalidError) Error() string { return "the instance breaks its schema" }

// Fields are what's wrong, field by field, for an instance that came in a field
// of a request.
func (e *InvalidError) Fields(in string) []fielderr.Field {
	fields := make([]fielderr.Field, len(e.problems))
	for i, p := range e.problems {
		fields[i] = fielderr.Field{Field: strings.Join(append([]string{in}, p.path...), "."), Message: p.message}
	}
	return fields
}

// add finds what's wrong, down to the fields. The library says that a field is
// missing or unknown on the object it's in, so those are named here.
func (e *InvalidError) add(err *jsonschema.ValidationError) {
	at := func(field string) []string { return append(slices.Clone(err.InstanceLocation), field) }
	switch wrong := err.ErrorKind.(type) {
	case *kind.Required:
		for _, field := range wrong.Missing {
			e.problems = append(e.problems, problem{at(field), "it's required"})
		}
		return
	case *kind.AdditionalProperties:
		for _, field := range wrong.Properties {
			e.problems = append(e.problems, problem{at(field), "the schema has no such field"})
		}
		return
	}
	if len(err.Causes) == 0 {
		e.problems = append(e.problems, problem{err.InstanceLocation, err.DetailedOutput().Error.String()})
	}
	for _, cause := range err.Causes {
		e.add(cause)
	}
}
