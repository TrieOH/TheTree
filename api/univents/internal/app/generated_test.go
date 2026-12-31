package app

import (
	"testing"

	"lib/testing/apitest"
	"univents/gen/errs"
	"univents/gen/problems"
)

func TestGenerated(t *testing.T) {
	apitest.Errors{
		Mapper:      problems.Mapper(nil),
		Constraints: problems.Constraints(),
		IdentityX:   true, Forbidden: []error{errs.ErrLegalAcceptanceOverdue},
	}.Check(t)
}
