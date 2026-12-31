package app

import (
	"net/http"
	"testing"

	"wspr/gen/errs"
	"wspr/gen/problems"

	"lib/testing/apitest"
)

func TestGenerated(t *testing.T) {
	apitest.Errors{
		Mapper:      problems.Mapper(nil),
		Constraints: problems.Constraints(),
		Statuses: map[string]int{
			"admins_singleton_check":       http.StatusConflict,
			"service_keys_lookup_hash_idx": http.StatusInternalServerError, // two random values that are the same
		},
		Unauthorized: []error{errs.ErrInvalidServiceKey},
	}.Check(t)
}
