package app

import (
	"cmp"
	"reflect"
	"slices"
	"testing"

	spec "IdentityX"
	"IdentityX/internal/problems"

	"github.com/TrieOH/ts/kit/openapispec"
)

// The auth chains are built from the generated operations, not from the
// spec, so the two must say the same.
func TestGeneratedOperationsMatchSpec(t *testing.T) {
	want, err := openapispec.Operations(spec.OpenAPISpec)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(want, func(a, b openapispec.Operation) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Method, b.Method))
	})
	if len(want) == 0 || !reflect.DeepEqual(problems.Operations, want) {
		t.Errorf("problems.Operations and the spec differ (%d and %d operations): run just gen identityx", len(problems.Operations), len(want))
	}
}
