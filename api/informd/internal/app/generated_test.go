package app

import (
	"testing"

	"Informd/gen/errs"
	"Informd/gen/problems"

	"lib/testing/apitest"
)

func TestGenerated(t *testing.T) {
	apitest.Errors{
		Mapper:      problems.Mapper(nil),
		Constraints: problems.Constraints(),
		IdentityX:   true, Forbidden: []error{errs.ErrLegalAcceptanceOverdue},
	}.Check(t)
}
