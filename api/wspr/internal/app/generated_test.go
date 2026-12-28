package app

import (
	"net/http"
	"testing"

	spec "wspr"
	"wspr/gen/errs"
	"wspr/gen/problems"

	"github.com/TrieOH/ts/kit/backend/backendtest"
)

func TestGenerated(t *testing.T) {
	backendtest.Check(t, backendtest.Generated{
		Spec: spec.OpenAPISpec, Operations: problems.Operations, Errors: problems.Mapper(nil),
		Constraints: problems.Constraints(), Migrations: "../../db/migrations",
		Statuses: map[string]int{
			"admins_singleton_check":       http.StatusConflict,
			"service_keys_lookup_hash_idx": http.StatusInternalServerError, // two random values that are the same
		},
		Unauthorized: []error{errs.ErrInvalidServiceKey},
	})
}
