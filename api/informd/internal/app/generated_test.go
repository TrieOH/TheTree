package app

import (
	"testing"

	spec "Informd"
	"Informd/gen/errs"
	"Informd/gen/problems"

	"github.com/TrieOH/ts/kit/backend/backendtest"
)

func TestGenerated(t *testing.T) {
	backendtest.Check(t, backendtest.Generated{
		Spec: spec.OpenAPISpec, Operations: problems.Operations, Errors: problems.Mapper(nil),
		Constraints: problems.Constraints(), Migrations: "../../db/migrations",
		IdentityX: true, Forbidden: []error{errs.ErrLegalAcceptanceOverdue},
	})
}
