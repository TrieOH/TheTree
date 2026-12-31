package app

import (
	"testing"

	"lib/testing/apitest"
	"payssage/gen/errs"
	"payssage/gen/problems"
)

func TestGenerated(t *testing.T) {
	apitest.Errors{
		Mapper:      problems.Mapper(Problem),
		Constraints: problems.Constraints(),
		IdentityX:   true, Forbidden: []error{errs.ErrLegalAcceptanceOverdue},
	}.Check(t)
}
